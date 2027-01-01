package main

import (
	"fmt"
	"strings"
)

const module = "github.com/403-html/sheaf/"

// place is a position in a file.
type place struct{ line, column int }

func (p place) before(other place) bool {
	return p.line < other.line || p.line == other.line && p.column < other.column
}

// block is a piece of code without a branch.
type block struct {
	from, to   place
	statements int
}

// parseProfile returns the blocks of each file, and if a test ran them. A block can have several lines.
func parseProfile(profile string) (map[string]map[block]bool, error) {
	files := map[string]map[block]bool{}
	for _, line := range strings.Split(strings.TrimSpace(profile), "\n") {
		if strings.HasPrefix(line, "mode:") {
			continue
		}
		name, numbers, _ := strings.Cut(line, ":")
		var piece block
		var count int
		if _, err := fmt.Sscanf(numbers, "%d.%d,%d.%d %d %d", &piece.from.line, &piece.from.column, &piece.to.line, &piece.to.column, &piece.statements, &count); err != nil {
			return nil, fmt.Errorf("bad line %q: %w", line, err)
		}
		name = strings.TrimPrefix(name, module)
		if files[name] == nil {
			files[name] = map[block]bool{}
		}
		files[name][piece] = files[name][piece] || count > 0
	}
	return files, nil
}
