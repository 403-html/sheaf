package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const code = `package some

func one(w any) (int, error) {
	if err != nil {
		return 0, err
	}
	if scanErr != nil {
		return 0, fmt.Errorf("scan: %w", scanErr)
	}
	if err != nil {
		reply(w, nil, err)
		return
	}
	if err != nil {
		return more(), err
	}
	if err != nil {
		log(err)
		more(err)
	}
	if err != nil {
		return 0, errors.New("other")
	}
	// uncovered: the computer has no such key
	if key == "" {
		return 1, nil
	}
	return 2, nil // uncovered: an old reason
}

// two asks the system.
// uncovered: needs a real keyring
func two() {
	more()
}
`

// profile makes lines such as "file:4.2,6.3 1 0" from "4-6 0".
func profile(blocks ...string) string {
	lines := []string{"mode: set"}
	for _, text := range blocks {
		var from, to, count int
		if _, err := fmt.Sscanf(text, "%d-%d %d", &from, &to, &count); err != nil {
			panic(err)
		}
		lines = append(lines, fmt.Sprintf("%ssome.go:%d.30,%d.3 1 %d", module, from, to, count))
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestCheck(t *testing.T) {
	read := func(name string) ([]byte, error) {
		if name != "some.go" {
			return nil, errors.New("unknown file")
		}
		return []byte(code), nil
	}
	result, err := check(profile("4-6 0", "7-9 0", "10-13 0", "14-16 0", "17-20 0", "21-23 0", "25-27 0", "28-28 0", "28-28 1", "33-35 0"), read)
	if err != nil {
		t.Fatal(err)
	}
	if result.total != 9 || result.tested != 1 || result.passed != 3 || result.explained != 2 {
		t.Error(*result)
	}
	var lines []int
	for _, problem := range result.problems {
		lines = append(lines, problem.line)
	}
	if !slices.Equal(lines, []int{14, 17, 21, 28}) {
		t.Error(result.problems)
	}
	for _, bad := range []string{"nonsense", "other.go:1.1,2.2 1 0"} {
		if _, err := check(bad, read); err == nil {
			t.Error("no error for", bad)
		}
	}
	if _, err := check(profile("1-2 0"), func(string) ([]byte, error) { return []byte("no Go"), nil }); err == nil {
		t.Error("no error for a file that is no Go")
	}
}
