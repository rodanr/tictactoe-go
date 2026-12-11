package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rodanr/tictactoe-go/internal/protocol"
)

const (
	dialTimeout  = 5 * time.Second
	writeTimeout = 5 * time.Second
)

var (
	endOutcomes = map[protocol.Result]string{
		protocol.ResultWin:  "You win!",
		protocol.ResultLose: "You lose.",
		protocol.ResultDraw: "It's a draw!",
	}
	endReasons = map[protocol.Reason]string{
		protocol.ReasonOpponentLeft: " (opponent left)",
		protocol.ReasonTimeout:      " (time ran out)",
	}
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "client: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "localhost:8080", "server TCP address")
	name := flag.String("name", "", "player name (optional)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dialer := net.Dialer{Timeout: dialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", *addr)
	if err != nil {
		return fmt.Errorf("connect %s: %w", *addr, err)
	}
	defer func() { _ = conn.Close() }()

	unregisterClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer unregisterClose()

	if err := sendMessage(conn, protocol.Message{Type: protocol.TypeJoin, Name: *name}); err != nil {
		return fmt.Errorf("send join: %w", err)
	}

	c := &client{conn: conn}
	return c.runLoop(ctx)
}

type incomingMessage struct {
	msg protocol.Message
	err error
}

type client struct {
	conn        net.Conn
	mark        string
	opponent    string
	board       []string
	turn        string
	inGame      bool
	pendingMove bool
}

func (c *client) runLoop(ctx context.Context) error {
	loopCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	serverMessages := readServerMessages(loopCtx, c.conn)
	userInput := readUserInput()

	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nDisconnected.")
			return nil

		case incoming := <-serverMessages:
			if incoming.err != nil {
				if ctx.Err() != nil {
					fmt.Println("\nDisconnected.")
					return nil
				}
				if errors.Is(incoming.err, io.EOF) {
					fmt.Println("Connection closed.")
					return nil
				}
				return fmt.Errorf("read: %w", incoming.err)
			}
			if done, err := c.handleMessage(incoming.msg); err != nil || done {
				return err
			}

		case line, ok := <-userInput:
			if !ok {
				return nil
			}
			if done, err := c.handleInput(line); err != nil || done {
				return err
			}
		}
	}
}

func (c *client) handleMessage(msg protocol.Message) (done bool, err error) {
	switch msg.Type {
	case protocol.TypeJoined:
		fmt.Printf("Joined as %s. Waiting for an opponent...\n", msg.Name)

	case protocol.TypeStart:
		c.mark = msg.Mark
		c.opponent = msg.Opponent
		c.board = msg.Board
		c.turn = msg.Turn
		c.inGame = true
		fmt.Printf("\nGame started! You are %s vs %s.\n\n%s", c.mark, c.opponent, renderBoard(c.board))
		c.promptTurn()

	case protocol.TypeState:
		c.pendingMove = false
		c.board = msg.Board
		c.turn = msg.Turn
		c.printMove(msg.Mark, msg.Cell)
		fmt.Print(renderBoard(c.board))
		c.promptTurn()

	case protocol.TypeError:
		c.pendingMove = false
		if msg.Code == protocol.CodeServerFull {
			return true, errors.New(msg.Error)
		}
		fmt.Println(msg.Error)
		if c.inGame && c.turn == c.mark {
			fmt.Printf("Your move (%s, 1-9): ", c.mark)
		}

	case protocol.TypeEnd:
		c.pendingMove = false
		if msg.Cell > 0 && msg.Mark != "" {
			c.printMove(msg.Mark, msg.Cell)
		}
		if len(msg.Board) == 9 {
			fmt.Print(renderBoard(msg.Board))
		}
		printEnd(msg.Result, msg.Reason)
		return true, nil
	}
	return false, nil
}

func (c *client) handleInput(raw string) (done bool, err error) {
	line := strings.TrimSpace(raw)
	switch {
	case line == "":
		if c.inGame && c.turn == c.mark && !c.pendingMove {
			fmt.Printf("Your move (%s, 1-9): ", c.mark)
		}
		return false, nil
	case line == "q" || line == "quit":
		return true, nil
	case !c.inGame:
		fmt.Println("Still waiting for an opponent...")
		return false, nil
	case c.pendingMove:
		fmt.Println("Move already sent, please wait...")
		return false, nil
	case c.turn != c.mark:
		fmt.Printf("Wait for %s's move.\n", c.opponent)
		return false, nil
	}

	cell, err := parseCell(line, c.board)
	if err != nil {
		fmt.Println(err)
		fmt.Printf("Your move (%s, 1-9): ", c.mark)
		return false, nil
	}
	if err := sendMessage(c.conn, protocol.Message{Type: protocol.TypeMove, Cell: cell}); err != nil {
		return true, fmt.Errorf("send move: %w", err)
	}
	c.pendingMove = true
	return false, nil
}

func (c *client) promptTurn() {
	if c.turn == c.mark {
		fmt.Printf("Your move (%s, 1-9): ", c.mark)
		return
	}
	fmt.Printf("Waiting for %s...\n", c.opponent)
}

func (c *client) printMove(mark string, cell int) {
	if mark == c.mark {
		fmt.Printf("\nYou (%s) played %d.\n", mark, cell)
		return
	}
	fmt.Printf("\n%s (%s) played %d.\n", c.opponent, mark, cell)
}

func printEnd(result protocol.Result, reason protocol.Reason) {
	if reason == protocol.ReasonShutdown {
		fmt.Println("\nDisconnected, please try again later.")
		return
	}
	outcome := endOutcomes[result]
	if outcome == "" {
		outcome = "Game over."
	}
	fmt.Printf("\n%s%s\n", outcome, endReasons[reason])
}

func sendMessage(conn net.Conn, msg protocol.Message) error {
	if err := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	return protocol.Write(conn, msg)
}

func readServerMessages(ctx context.Context, conn net.Conn) <-chan incomingMessage {
	ch := make(chan incomingMessage, 1)
	go func() {
		reader := protocol.NewReader(conn)
		for {
			msg, err := reader.Read()
			select {
			case ch <- incomingMessage{msg: msg, err: err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}

func readUserInput() <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			ch <- scanner.Text()
		}
	}()
	return ch
}
