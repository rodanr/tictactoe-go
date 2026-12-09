package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const MaxLineSize = 4096

type (
	Type   string
	Code   string
	Result string
	Reason string
)

const (
	TypeJoin   Type = "join"
	TypeMove   Type = "move"
	TypeJoined Type = "joined"
	TypeStart  Type = "start"
	TypeState  Type = "state"
	TypeEnd    Type = "end"
	TypeError  Type = "error"
)

const (
	CodeBadMessage  Code = "bad_message"
	CodeBadCell     Code = "bad_cell"
	CodeCellTaken   Code = "cell_taken"
	CodeNotYourTurn Code = "not_your_turn"
	CodeNotInGame   Code = "not_in_game"
	CodeServerFull  Code = "server_full"
)

const (
	ResultWin  Result = "win"
	ResultLose Result = "lose"
	ResultDraw Result = "draw"
	ResultNone Result = "none"
)

const (
	ReasonCompleted    Reason = "completed"
	ReasonOpponentLeft Reason = "opponent_left"
	ReasonTimeout      Reason = "timeout"
	ReasonShutdown     Reason = "shutdown"
)

type Message struct {
	Type     Type     `json:"type"`
	Name     string   `json:"name,omitempty"`
	Opponent string   `json:"opponent,omitempty"`
	Cell     int      `json:"cell,omitempty"`
	Mark     string   `json:"mark,omitempty"`
	Board    []string `json:"board,omitempty"`
	Turn     string   `json:"turn,omitempty"`
	Result   Result   `json:"result,omitempty"`
	Reason   Reason   `json:"reason,omitempty"`
	Code     Code     `json:"code,omitempty"`
	Error    string   `json:"error,omitempty"`
}

var (
	ErrLineTooLong = errors.New("protocol: line too long")
	ErrMalformed   = errors.New("protocol: malformed message")
)

type Reader struct {
	sc *bufio.Scanner
}

func NewReader(r io.Reader) *Reader {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 512), MaxLineSize)
	return &Reader{sc: sc}
}

// Read returns the next message, skipping blank lines. ErrLineTooLong stops the reader.
func (r *Reader) Read() (Message, error) {
	for r.sc.Scan() {
		line := bytes.TrimSpace(r.sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var m Message
		if err := json.Unmarshal(line, &m); err != nil {
			return Message{}, fmt.Errorf("%w: %w", ErrMalformed, err)
		}
		if m.Type == "" {
			return Message{}, fmt.Errorf("%w: missing type", ErrMalformed)
		}
		return m, nil
	}
	if err := r.sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return Message{}, fmt.Errorf("%w: %w", ErrLineTooLong, err)
		}
		return Message{}, err
	}
	return Message{}, io.EOF
}

// Write encodes m as a single newline-terminated JSON line in one Write call.
func Write(w io.Writer, m Message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("protocol: marshal: %w", err)
	}
	b = append(b, '\n')
	_, err = w.Write(b)
	return err
}
