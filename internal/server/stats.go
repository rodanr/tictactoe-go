package server

import "sync/atomic"

type Stats struct {
	ConnectionsActive   int64 `json:"connections_active"`
	PlayersWaiting      int64 `json:"players_waiting"`
	GamesActive         int64 `json:"games_active"`
	GamesTotal          int64 `json:"games_total"`
	MovesTotal          int64 `json:"moves_total"`
	ConnectionsRejected int64 `json:"connections_rejected"`
}

type counters struct {
	connectionsActive   atomic.Int64
	playersWaiting      atomic.Int64
	gamesActive         atomic.Int64
	gamesTotal          atomic.Int64
	movesTotal          atomic.Int64
	connectionsRejected atomic.Int64
}

func (c *counters) snapshot() Stats {
	return Stats{
		ConnectionsActive:   c.connectionsActive.Load(),
		PlayersWaiting:      c.playersWaiting.Load(),
		GamesActive:         c.gamesActive.Load(),
		GamesTotal:          c.gamesTotal.Load(),
		MovesTotal:          c.movesTotal.Load(),
		ConnectionsRejected: c.connectionsRejected.Load(),
	}
}
