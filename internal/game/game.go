package game

import "errors"

type Mark uint8

const (
	Empty Mark = iota
	X
	O
)

func (m Mark) String() string {
	switch m {
	case Empty:
		return ""
	case X:
		return "X"
	case O:
		return "O"
	default:
		return "invalid"
	}
}

func (m Mark) Other() Mark {
	switch m {
	case X:
		return O
	case O:
		return X
	default:
		return Empty
	}
}

type Status uint8

const (
	InProgress Status = iota
	Won
	Draw
)

func (s Status) String() string {
	switch s {
	case InProgress:
		return "in_progress"
	case Won:
		return "won"
	case Draw:
		return "draw"
	default:
		return "invalid"
	}
}

var (
	ErrGameOver    = errors.New("game is over")
	ErrInvalidMark = errors.New("invalid mark")
	ErrNotYourTurn = errors.New("not your turn")
	ErrBadCell     = errors.New("cell must be between 1 and 9")
	ErrCellTaken   = errors.New("cell is already taken")
)

var winLines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

// Game holds match state. Not safe for concurrent use.
type Game struct {
	board  [9]Mark
	status Status
	winner Mark
	moves  int
}

// New starts a game with X first.
func New() *Game {
	return &Game{}
}

// Play places m on cell 1-9.
func (g *Game) Play(m Mark, cell int) error {
	if g.status != InProgress {
		return ErrGameOver
	}
	if m != X && m != O {
		return ErrInvalidMark
	}
	if m != g.Turn() {
		return ErrNotYourTurn
	}
	if cell < 1 || cell > len(g.board) {
		return ErrBadCell
	}

	idx := cell - 1
	if g.board[idx] != Empty {
		return ErrCellTaken
	}

	g.board[idx] = m
	g.moves++

	if g.hasWon(m) {
		g.status = Won
		g.winner = m
	} else if g.moves == len(g.board) {
		g.status = Draw
	}
	return nil
}

func (g *Game) Board() [9]Mark { return g.board }
func (g *Game) Status() Status { return g.status }
func (g *Game) Winner() Mark   { return g.winner }
func (g *Game) Moves() int     { return g.moves }

func (g *Game) Turn() Mark {
	if g.status != InProgress {
		return Empty
	}
	if g.moves%2 == 0 {
		return X
	}
	return O
}

func (g *Game) hasWon(m Mark) bool {
	for _, l := range winLines {
		if g.board[l[0]] == m && g.board[l[1]] == m && g.board[l[2]] == m {
			return true
		}
	}
	return false
}
