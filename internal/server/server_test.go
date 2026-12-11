package server_test

import (
	"log/slog"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/rodanr/tictactoe-go/internal/protocol"
	"github.com/rodanr/tictactoe-go/internal/server"
)

func TestFullGame(t *testing.T) {
	x, o := startGame(t, server.Config{})

	moves := []struct {
		player *client
		cell   int
	}{
		{x, 1}, {o, 4}, {x, 2}, {o, 5}, {x, 3},
	}

	var lastX, lastO protocol.Message
	for _, m := range moves {
		m.player.send(t, protocol.Message{Type: protocol.TypeMove, Cell: m.cell})
		lastX = x.read(t)
		lastO = o.read(t)
	}
	if lastX.Result != protocol.ResultWin || lastO.Result != protocol.ResultLose {
		t.Errorf("results = (%q, %q), want (win, lose)", lastX.Result, lastO.Result)
	}
}

func TestOpponentDisconnect(t *testing.T) {
	x, o := startGame(t, server.Config{})

	if err := x.conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if end := o.read(t); end.Result != protocol.ResultWin || end.Reason != protocol.ReasonOpponentLeft {
		t.Errorf("end = %+v, want win/opponent_left", end)
	}
}

func TestTurnTimeout(t *testing.T) {
	x, o := startGame(t, server.Config{TurnTimeout: 80 * time.Millisecond})

	if end := x.read(t); end.Result != protocol.ResultLose || end.Reason != protocol.ReasonTimeout {
		t.Errorf("X end = %+v, want lose/timeout", end)
	}
	if end := o.read(t); end.Result != protocol.ResultWin || end.Reason != protocol.ReasonTimeout {
		t.Errorf("O end = %+v, want win/timeout", end)
	}
}

func TestConcurrentGames(t *testing.T) {
	const games = 50
	srv, addr := startServer(t, server.Config{MaxConnections: 200})

	var wg sync.WaitGroup
	for range games * 2 {
		wg.Go(func() {
			if err := runBotClient(addr); err != nil {
				t.Errorf("bot failed: %v", err)
			}
		})
	}
	wg.Wait()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if srv.Stats().GamesTotal == games {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Errorf("GamesTotal = %d, want %d", srv.Stats().GamesTotal, games)
}

type client struct {
	conn net.Conn
	r    *protocol.Reader
}

func startServer(t *testing.T, cfg server.Config) (*server.Server, string) {
	t.Helper()
	cfg.Logger = slog.New(slog.DiscardHandler)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := server.New(cfg)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(t.Context(), ln) }()
	t.Cleanup(func() {
		if err := <-done; err != nil {
			t.Errorf("Serve() = %v", err)
		}
	})
	return srv, ln.Addr().String()
}

func startGame(t *testing.T, cfg server.Config) (x, o *client) {
	t.Helper()
	_, addr := startServer(t, cfg)

	a := dial(t, addr, "alice")
	b := dial(t, addr, "bob")
	startA, startB := a.read(t), b.read(t)
	switch {
	case startA.Mark == "X" && startB.Mark == "O":
		return a, b
	case startA.Mark == "O" && startB.Mark == "X":
		return b, a
	default:
		t.Fatalf("unexpected start marks: %q, %q", startA.Mark, startB.Mark)
		return nil, nil
	}
}

func runBotClient(addr string) error {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	if err := protocol.Write(conn, protocol.Message{Type: protocol.TypeJoin}); err != nil {
		return err
	}

	r := protocol.NewReader(conn)
	if _, err := r.Read(); err != nil {
		return err
	}
	msg, err := r.Read()
	if err != nil {
		return err
	}
	myMark := msg.Mark

	for msg.Type != protocol.TypeEnd {
		if msg.Turn == myMark {
			move := protocol.Message{
				Type: protocol.TypeMove,
				Cell: slices.Index(msg.Board, "") + 1,
			}
			if err := protocol.Write(conn, move); err != nil {
				return err
			}
		}
		msg, err = r.Read()
		if err != nil {
			return err
		}
	}
	return nil
}

func dial(t *testing.T, addr, name string) *client {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	c := &client{conn: conn, r: protocol.NewReader(conn)}
	c.send(t, protocol.Message{Type: protocol.TypeJoin, Name: name})
	c.read(t)
	return c
}

func (c *client) send(t *testing.T, m protocol.Message) {
	t.Helper()
	if err := protocol.Write(c.conn, m); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func (c *client) read(t *testing.T) protocol.Message {
	t.Helper()
	if err := c.conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	m, err := c.r.Read()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return m
}
