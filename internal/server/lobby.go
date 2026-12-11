package server

import (
	"log/slog"
	"sync"
	"time"

	"github.com/rodanr/tictactoe-go/internal/game"
	"github.com/rodanr/tictactoe-go/internal/protocol"
)

var shutdownMsg = protocol.Message{
	Type:   protocol.TypeEnd,
	Result: protocol.ResultNone,
	Reason: protocol.ReasonShutdown,
}

type seat struct {
	sess *session
	mark game.Mark
}

type lobby struct {
	mu          sync.Mutex
	waiting     *connection
	seats       map[*connection]seat
	closed      bool
	nextGame    uint64
	turnTimeout time.Duration
	counters    *counters
	log         *slog.Logger
}

func newLobby(turnTimeout time.Duration, c *counters, log *slog.Logger) *lobby {
	return &lobby{
		seats:       make(map[*connection]seat),
		turnTimeout: turnTimeout,
		counters:    c,
		log:         log,
	}
}

func (l *lobby) join(c *connection) (sess *session, accepted bool) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		_ = c.send(shutdownMsg)
		return nil, false
	}
	if l.waiting == nil {
		l.waiting = c
		l.counters.playersWaiting.Store(1)
		l.mu.Unlock()
		return nil, true
	}

	x := l.waiting
	l.waiting = nil
	l.counters.playersWaiting.Store(0)
	l.nextGame++

	sess = newSession(l.nextGame, x, c, l.turnTimeout, l.counters, l.log)
	l.seats[x] = seat{sess: sess, mark: game.X}
	l.seats[c] = seat{sess: sess, mark: game.O}
	l.counters.gamesActive.Add(1)
	l.mu.Unlock()
	return sess, true
}

func (l *lobby) seat(c *connection) (*session, game.Mark) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.seats[c]
	return st.sess, st.mark
}

func (l *lobby) leave(c *connection) (*session, game.Mark) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waiting == c {
		l.waiting = nil
		l.counters.playersWaiting.Store(0)
		return nil, game.Empty
	}
	st := l.seats[c]
	delete(l.seats, c)
	return st.sess, st.mark
}

func (l *lobby) shutdown() {
	l.mu.Lock()
	l.closed = true
	w := l.waiting
	l.waiting = nil
	l.counters.playersWaiting.Store(0)
	l.mu.Unlock()

	if w != nil {
		_ = w.send(shutdownMsg)
		w.closeWrite()
	}
}
