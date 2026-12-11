package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/rodanr/tictactoe-go/internal/protocol"
)

const (
	defaultMaxConnections  = 1000
	defaultJoinTimeout     = 10 * time.Second
	defaultTurnTimeout     = 60 * time.Second
	defaultWriteTimeout    = 5 * time.Second
	defaultShutdownTimeout = 5 * time.Second
	maxNameRunes           = 20
)

type Config struct {
	MaxConnections  int
	JoinTimeout     time.Duration
	TurnTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	Logger          *slog.Logger
}

type Server struct {
	cfg         Config
	log         *slog.Logger
	lobby       *lobby
	sem         chan struct{}
	wg          sync.WaitGroup
	mu          sync.Mutex
	connections map[*connection]struct{}
	nextID      atomic.Uint64
	draining    atomic.Bool
	counters    counters
}

func New(cfg Config) *Server {
	if cfg.MaxConnections <= 0 {
		cfg.MaxConnections = defaultMaxConnections
	}
	if cfg.JoinTimeout <= 0 {
		cfg.JoinTimeout = defaultJoinTimeout
	}
	if cfg.TurnTimeout <= 0 {
		cfg.TurnTimeout = defaultTurnTimeout
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = defaultWriteTimeout
	}
	if cfg.ShutdownTimeout <= 0 {
		cfg.ShutdownTimeout = defaultShutdownTimeout
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	s := &Server{
		cfg:         cfg,
		log:         cfg.Logger,
		sem:         make(chan struct{}, cfg.MaxConnections),
		connections: make(map[*connection]struct{}),
	}
	s.lobby = newLobby(cfg.TurnTimeout, &s.counters, cfg.Logger)
	return s
}

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	stopAccept := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stopAccept()

	var backoff time.Duration
	for {
		nc, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
				break
			}
			s.log.Warn("accept failed", "err", err)
			backoff = waitBackoff(ctx, backoff)
			if ctx.Err() != nil {
				break
			}
			continue
		}
		backoff = 0

		select {
		case s.sem <- struct{}{}:
		default:
			s.rejectConnection(nc)
			continue
		}

		c := s.newConnection(nc)
		s.trackConnection(c)
		s.counters.connectionsActive.Add(1)
		s.wg.Go(func() { s.handle(ctx, c) })
	}

	s.drain()
	return nil
}

func (s *Server) Stats() Stats {
	return s.counters.snapshot()
}

func (s *Server) HealthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if s.draining.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("{\"status\":\"draining\"}\n"))
			return
		}
		_, _ = w.Write([]byte("{\"status\":\"ok\"}\n"))
	})
}

func (s *Server) handle(ctx context.Context, c *connection) {
	c.log.Debug("connection opened", "remote", c.nc.RemoteAddr().String())
	defer func() {
		s.untrackConnection(c)
		c.close()
		<-s.sem
		s.counters.connectionsActive.Add(-1)
		c.log.Debug("connection closed")
	}()

	name, ok := s.readJoin(ctx, c)
	if !ok {
		return
	}
	c.name = name
	c.log.Info("player joined", "player", c.name)
	if err := c.send(protocol.Message{Type: protocol.TypeJoined, Name: c.name}); err != nil {
		return
	}

	sess, accepted := s.lobby.join(c)
	if !accepted {
		return
	}
	if sess != nil {
		s.wg.Go(func() {
			sess.run(ctx)
		})
	}

	s.readLoop(c)

	if sess, mark := s.lobby.leave(c); sess != nil {
		sess.submit(event{kind: evLeft, mark: mark})
	}
}

func (s *Server) readJoin(ctx context.Context, c *connection) (name string, ok bool) {
	stopJoin := context.AfterFunc(ctx, c.close)
	defer stopJoin()

	_ = c.nc.SetReadDeadline(time.Now().Add(s.cfg.JoinTimeout))
	msg, err := c.r.Read()
	if err != nil {
		switch {
		case errors.Is(err, protocol.ErrMalformed):
			_ = c.sendError(protocol.CodeBadMessage, "malformed message")
		case errors.Is(err, protocol.ErrLineTooLong):
			_ = c.sendError(protocol.CodeBadMessage, "message too long")
		}
		return "", false
	}
	if msg.Type != protocol.TypeJoin {
		_ = c.sendError(protocol.CodeBadMessage, "first message must be join")
		return "", false
	}
	_ = c.nc.SetReadDeadline(time.Time{})
	return sanitizeName(msg.Name, c.id), true
}

func (s *Server) readLoop(c *connection) {
	for {
		msg, err := c.r.Read()
		if err != nil {
			switch {
			case errors.Is(err, protocol.ErrMalformed):
				_ = c.sendError(protocol.CodeBadMessage, "malformed message")
				continue
			case errors.Is(err, protocol.ErrLineTooLong):
				_ = c.sendError(protocol.CodeBadMessage, "message too long")
			}
			return
		}
		switch msg.Type {
		case protocol.TypeMove:
			sess, mark := s.lobby.seat(c)
			if sess == nil {
				_ = c.sendError(protocol.CodeNotInGame, "not in a game yet")
				continue
			}
			sess.submit(event{kind: evMove, mark: mark, cell: msg.Cell})
		default:
			_ = c.sendError(protocol.CodeBadMessage, "unexpected message type")
		}
	}
}

func waitBackoff(ctx context.Context, prev time.Duration) time.Duration {
	next := 5 * time.Millisecond
	if prev > 0 {
		next = min(prev*2, time.Second)
	}
	t := time.NewTimer(next)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
	return next
}

func (s *Server) rejectConnection(nc net.Conn) {
	s.counters.connectionsRejected.Add(1)
	s.log.Warn("connection rejected", "remote", nc.RemoteAddr().String(), "reason", "server_full")
	_ = nc.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
	_ = protocol.Write(nc, protocol.Message{
		Type:  protocol.TypeError,
		Code:  protocol.CodeServerFull,
		Error: "server is at capacity",
	})
	_ = nc.Close()
}

func (s *Server) drain() {
	s.draining.Store(true)
	s.log.Info("shutdown started", "active_games", s.counters.gamesActive.Load())
	s.lobby.shutdown()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	timer := time.NewTimer(s.cfg.ShutdownTimeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		s.closeAllConnections()
		<-done
	}
	s.log.Info("shutdown complete")
}

func (s *Server) newConnection(nc net.Conn) *connection {
	id := s.nextID.Add(1)
	return &connection{
		id:           id,
		nc:           nc,
		r:            protocol.NewReader(nc),
		log:          s.log.With("connection", id),
		writeTimeout: s.cfg.WriteTimeout,
	}
}

func (s *Server) trackConnection(c *connection) {
	s.mu.Lock()
	s.connections[c] = struct{}{}
	s.mu.Unlock()
}

func (s *Server) untrackConnection(c *connection) {
	s.mu.Lock()
	delete(s.connections, c)
	s.mu.Unlock()
}

func (s *Server) closeAllConnections() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.connections {
		c.close()
	}
}

func sanitizeName(raw string, id uint64) string {
	cleaned := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw))
	if cleaned == "" {
		return fmt.Sprintf("player-%d", id)
	}
	runes := []rune(cleaned)
	if len(runes) > maxNameRunes {
		return string(runes[:maxNameRunes])
	}
	return cleaned
}
