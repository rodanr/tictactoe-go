package protocol_test

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/rodanr/tictactoe-go/internal/protocol"
)

func TestRoundTrip(t *testing.T) {
	want := []protocol.Message{
		{Type: protocol.TypeJoin, Name: "alice"},
		{Type: protocol.TypeStart, Mark: "X", Opponent: "bob", Board: make([]string, 9), Turn: "X"},
		{Type: protocol.TypeEnd, Result: protocol.ResultWin, Reason: protocol.ReasonCompleted, Cell: 9, Mark: "X"},
	}

	var buf bytes.Buffer
	for _, m := range want {
		if err := protocol.Write(&buf, m); err != nil {
			t.Fatalf("Write(%+v) = %v, want nil", m, err)
		}
	}

	r := protocol.NewReader(&buf)
	for _, w := range want {
		got, err := r.Read()
		if err != nil || !reflect.DeepEqual(got, w) {
			t.Fatalf("Read() = (%+v, %v), want %+v", got, err, w)
		}
	}
	if _, err := r.Read(); !errors.Is(err, io.EOF) {
		t.Errorf("Read() after last message = %v, want io.EOF", err)
	}
}

func TestReadTolerantFraming(t *testing.T) {
	input := "\n  \n{\"type\":\"move\",\"cell\":5}\r\n"
	r := protocol.NewReader(iotest.OneByteReader(strings.NewReader(input)))

	got, err := r.Read()
	if err != nil || got.Type != protocol.TypeMove || got.Cell != 5 {
		t.Errorf("Read() = (%+v, %v), want move 5", got, err)
	}
}

func TestReadErrors(t *testing.T) {
	tooLong := `{"type":"join","name":"` + strings.Repeat("a", protocol.MaxLineSize) + `"}` + "\n"
	tests := []struct {
		name  string
		input string
		want  error
	}{
		{"malformed json", "{not json}\n", protocol.ErrMalformed},
		{"missing type", "{\"cell\":5}\n", protocol.ErrMalformed},
		{"non-object json", "123\n", protocol.ErrMalformed},
		{"line too long", tooLong, protocol.ErrLineTooLong},
		{"empty stream", "", io.EOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := protocol.NewReader(strings.NewReader(tc.input))
			if _, err := r.Read(); !errors.Is(err, tc.want) {
				t.Errorf("Read() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestReadRecoversAfterMalformed(t *testing.T) {
	r := protocol.NewReader(strings.NewReader("{bad}\n{\"type\":\"move\",\"cell\":3}\n"))
	r.Read()

	got, err := r.Read()
	if err != nil || got.Type != protocol.TypeMove || got.Cell != 3 {
		t.Errorf("Read() = (%+v, %v), want move 3", got, err)
	}
}

func TestWriteSingleCall(t *testing.T) {
	var w countingWriter
	if err := protocol.Write(&w, protocol.Message{Type: protocol.TypeMove, Cell: 5}); err != nil {
		t.Fatalf("Write() = %v, want nil", err)
	}
	if w.calls != 1 || !bytes.HasSuffix(w.buf.Bytes(), []byte("\n")) {
		t.Errorf("Write() made %d calls, output %q; want 1 call ending in newline", w.calls, w.buf.String())
	}
}

type countingWriter struct {
	buf   bytes.Buffer
	calls int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.calls++
	return w.buf.Write(p)
}
