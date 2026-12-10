package main

import "testing"

func TestRenderBoard(t *testing.T) {
	board := []string{"X", "", "", "", "O", "", "", "", "X"}
	want := " X | 2 | 3\n" +
		"---+---+---\n" +
		" 4 | O | 6\n" +
		"---+---+---\n" +
		" 7 | 8 | X\n"
	if got := renderBoard(board); got != want {
		t.Errorf("renderBoard() =\n%s\nwant:\n%s", got, want)
	}
}

func TestParseCell(t *testing.T) {
	board := []string{"X", "", "", "", "O", "", "", "", ""}
	tests := []struct {
		input   string
		want    int
		wantErr bool
	}{
		{"2", 2, false},
		{" 9 ", 9, false},
		{"0", 0, true},
		{"10", 0, true},
		{"abc", 0, true},
		{"5", 0, true},
	}
	for _, tc := range tests {
		got, err := parseCell(tc.input, board)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("parseCell(%q) = (%d, %v), want (%d, err=%v)", tc.input, got, err, tc.want, tc.wantErr)
		}
	}
}
