package server

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/rodanr/tictactoe-go/internal/game"
	"github.com/rodanr/tictactoe-go/internal/protocol"
)

type eventKind uint8

const (
	evMove eventKind = iota
	evLeft
)

type event struct {
	kind eventKind
	mark game.Mark
	cell int
}

type session struct {
	players     [3]*connection // indexed by game.Mark (X=1, O=2)
	gone        [3]bool
	game        *game.Game
	events      chan event
	done        chan struct{}
	startedAt   time.Time
	turnTimeout time.Duration
	counters    *counters
	log         *slog.Logger
}

func newSession(id uint64, x, o *connection, turnTimeout time.Duration, c *counters, log *slog.Logger) *session {
	s := &session{
		game:        game.New(),
		events:      make(chan event, 4),
		done:        make(chan struct{}),
		turnTimeout: turnTimeout,
		counters:    c,
		log:         log.With("game", id),
	}
	s.players[game.X] = x
	s.players[game.O] = o
	return s
}

func (s *session) submit(e event) {
	select {
	case s.events <- e:
	case <-s.done:
	}
}

func (s *session) run(ctx context.Context) {
	s.startedAt = time.Now()
	defer func() {
		close(s.done)
		s.players[game.X].closeWrite()
		s.players[game.O].closeWrite()
		s.counters.gamesActive.Add(-1)
		s.counters.gamesTotal.Add(1)
	}()

	if ctx.Err() != nil {
		s.finish(game.Empty, protocol.ReasonShutdown, game.Empty, 0)
		return
	}

	s.log.Info("game started", "x", s.players[game.X].name, "o", s.players[game.O].name)
	if !s.sendStart() {
		return
	}

	timer := time.NewTimer(s.turnTimeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			s.finish(game.Empty, protocol.ReasonShutdown, game.Empty, 0)
			return
		case <-timer.C:
			loser := s.game.Turn()
			s.finish(loser.Other(), protocol.ReasonTimeout, game.Empty, 0)
			return
		case e := <-s.events:
			switch e.kind {
			case evLeft:
				s.forfeit(e.mark)
				return
			case evMove:
				if gameOver := s.handleMove(e, timer); gameOver {
					return
				}
			}
		}
	}
}

func (s *session) sendStart() bool {
	board := boardSlice(s.game.Board())
	for _, m := range [2]game.Mark{game.X, game.O} {
		err := s.players[m].send(protocol.Message{
			Type:     protocol.TypeStart,
			Mark:     m.String(),
			Opponent: s.players[m.Other()].name,
			Board:    board,
			Turn:     s.game.Turn().String(),
		})
		if err != nil {
			s.forfeit(m)
			return false
		}
	}
	return true
}

// handleMove applies a move, notifies players, and reports whether the game ended.
func (s *session) handleMove(e event, timer *time.Timer) bool {
	if err := s.game.Play(e.mark, e.cell); err != nil {
		if s.players[e.mark].sendError(codeFor(err), err.Error()) != nil {
			s.forfeit(e.mark)
			return true
		}
		return false
	}

	s.counters.movesTotal.Add(1)
	s.log.Debug("move", "mark", e.mark, "cell", e.cell)

	if s.game.Status() != game.InProgress {
		s.finish(s.game.Winner(), protocol.ReasonCompleted, e.mark, e.cell)
		return true
	}

	state := protocol.Message{
		Type:  protocol.TypeState,
		Board: boardSlice(s.game.Board()),
		Turn:  s.game.Turn().String(),
		Cell:  e.cell,
		Mark:  e.mark.String(),
	}
	for _, m := range [2]game.Mark{game.X, game.O} {
		if s.players[m].send(state) != nil {
			s.forfeit(m)
			return true
		}
	}

	// Only valid moves reset the clock, so bad input can't stall the game.
	timer.Reset(s.turnTimeout)
	return false
}

func (s *session) forfeit(loser game.Mark) {
	s.gone[loser] = true
	s.finish(loser.Other(), protocol.ReasonOpponentLeft, game.Empty, 0)
}

func (s *session) finish(winner game.Mark, reason protocol.Reason, lastMark game.Mark, lastCell int) {
	board := boardSlice(s.game.Board())
	for _, m := range [2]game.Mark{game.X, game.O} {
		if s.gone[m] {
			continue
		}
		var res protocol.Result
		switch {
		case reason == protocol.ReasonShutdown:
			res = protocol.ResultNone
		case winner == game.Empty:
			res = protocol.ResultDraw
		case winner == m:
			res = protocol.ResultWin
		default:
			res = protocol.ResultLose
		}
		_ = s.players[m].send(protocol.Message{
			Type:   protocol.TypeEnd,
			Board:  board,
			Result: res,
			Reason: reason,
			Mark:   lastMark.String(),
			Cell:   lastCell,
		})
	}
	s.log.Info("game ended",
		"winner", winner.String(),
		"reason", reason,
		"moves", s.game.Moves(),
		"duration", time.Since(s.startedAt),
	)
}

func boardSlice(b [9]game.Mark) []string {
	out := make([]string, len(b))
	for i, m := range b {
		out[i] = m.String()
	}
	return out
}

func codeFor(err error) protocol.Code {
	switch {
	case errors.Is(err, game.ErrNotYourTurn):
		return protocol.CodeNotYourTurn
	case errors.Is(err, game.ErrBadCell):
		return protocol.CodeBadCell
	case errors.Is(err, game.ErrCellTaken):
		return protocol.CodeCellTaken
	default:
		return protocol.CodeNotInGame
	}
}
