package game_test

import (
	"errors"
	"testing"

	"github.com/rodanr/tictactoe-go/internal/game"
)

func TestNew(t *testing.T) {
	g := game.New()
	if g.Status() != game.InProgress || g.Turn() != game.X || g.Winner() != game.Empty || g.Moves() != 0 {
		t.Errorf("New() = {%v %v %v %d}, want {in_progress X  0}", g.Status(), g.Turn(), g.Winner(), g.Moves())
	}
}

func TestFinished(t *testing.T) {
	// Cells are numbered 1-9, left to right, top to bottom.
	tests := []struct {
		name   string
		moves  []int
		status game.Status
		winner game.Mark
	}{
		{"top row X", []int{1, 4, 2, 5, 3}, game.Won, game.X},
		{"middle row X", []int{4, 1, 5, 2, 6}, game.Won, game.X},
		{"bottom row X", []int{7, 1, 8, 2, 9}, game.Won, game.X},
		{"left col O", []int{2, 1, 3, 4, 9, 7}, game.Won, game.O},
		{"middle col O", []int{1, 2, 3, 5, 9, 8}, game.Won, game.O},
		{"right col O", []int{1, 3, 2, 6, 8, 9}, game.Won, game.O},
		{"main diagonal X", []int{1, 2, 5, 3, 9}, game.Won, game.X},
		{"anti diagonal O", []int{1, 3, 2, 5, 8, 7}, game.Won, game.O},
		{"win on 9th move", []int{1, 2, 3, 4, 5, 6, 8, 7, 9}, game.Won, game.X},
		{"draw", []int{1, 2, 3, 5, 4, 6, 8, 7, 9}, game.Draw, game.Empty},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := playMoves(t, tc.moves...)
			if g.Status() != tc.status || g.Winner() != tc.winner || g.Turn() != game.Empty || g.Moves() != len(tc.moves) {
				t.Errorf("got {%v %v %v %d}, want {%v %v  %d}",
					g.Status(), g.Winner(), g.Turn(), g.Moves(), tc.status, tc.winner, len(tc.moves))
			}
		})
	}
}

func TestPlayErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup []int
		mark  game.Mark
		cell  int
		want  error
	}{
		{"empty mark", nil, game.Empty, 1, game.ErrInvalidMark},
		{"invalid mark", nil, game.Mark(99), 1, game.ErrInvalidMark},
		{"O on X turn", nil, game.O, 1, game.ErrNotYourTurn},
		{"cell zero", nil, game.X, 0, game.ErrBadCell},
		{"cell too high", nil, game.X, 10, game.ErrBadCell},
		{"cell taken", []int{5}, game.O, 5, game.ErrCellTaken},
		{"game over", []int{1, 4, 2, 5, 3}, game.O, 9, game.ErrGameOver},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := playMoves(t, tc.setup...)
			before := *g
			if err := g.Play(tc.mark, tc.cell); !errors.Is(err, tc.want) {
				t.Errorf("Play(%v, %d) = %v, want %v", tc.mark, tc.cell, err, tc.want)
			}
			if *g != before {
				t.Errorf("failed Play changed state: got %+v, want %+v", *g, before)
			}
		})
	}
}

// playMoves plays cells in order, alternating X and O starting with X.
func playMoves(t *testing.T, cells ...int) *game.Game {
	t.Helper()
	g := game.New()
	mark := game.X
	for _, cell := range cells {
		if err := g.Play(mark, cell); err != nil {
			t.Fatalf("Play(%v, %d) = %v, want nil", mark, cell, err)
		}
		mark = mark.Other()
	}
	return g
}
