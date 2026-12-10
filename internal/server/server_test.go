package server_test

import (
	"log/slog"
	"net"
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

type client struct {
	conn net.Conn
	r    *protocol.Reader
}

func startGame(t *testing.T, cfg server.Config) (x, o *client) {
	t.Helper()
	cfg.Logger = slog.New(slog.DiscardHandler)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- server.New(cfg).Serve(t.Context(), ln) }()
	t.Cleanup(func() {
		if err := <-done; err != nil {
			t.Errorf("Serve() = %v", err)
		}
	})

	a := dial(t, ln.Addr().String(), "alice")
	b := dial(t, ln.Addr().String(), "bob")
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
