package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func renderBoard(board []string) string {
	cellLabel := func(index int) string {
		if index < len(board) && board[index] != "" {
			return board[index]
		}
		return strconv.Itoa(index + 1)
	}

	var out strings.Builder
	for row := range 3 {
		if row > 0 {
			out.WriteString("---+---+---\n")
		}
		start := row * 3
		_, _ = fmt.Fprintf(&out, " %s | %s | %s\n", cellLabel(start), cellLabel(start+1), cellLabel(start+2))
	}
	return out.String()
}

func parseCell(raw string, board []string) (int, error) {
	cell, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || cell < 1 || cell > 9 {
		return 0, errors.New("enter a cell number from 1 to 9")
	}
	if len(board) == 9 && board[cell-1] != "" {
		return 0, fmt.Errorf("cell %d is already taken", cell)
	}
	return cell, nil
}
