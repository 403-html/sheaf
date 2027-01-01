// Cover fails if a statement is neither tested nor explained: go run ./tools/cover <profile>.
// The explanation is a comment on the line or above it, or above the function: "// uncovered: why".
package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
)

// uncovered: a test cannot end its own process
func main() {
	log.SetFlags(0)
	isGood, err := run(os.Args[1:], os.Stdout)
	if err != nil {
		log.Fatal(err)
	}
	if !isGood {
		os.Exit(1)
	}
}

// run prints each problem. It is true if there is none.
func run(args []string, out io.Writer) (bool, error) {
	if len(args) != 1 {
		return false, errors.New("usage: go run ./tools/cover <profile>")
	}
	profile, err := os.ReadFile(args[0])
	if err != nil {
		return false, err
	}
	result, err := check(string(profile), os.ReadFile)
	if err != nil {
		return false, err
	}
	for _, problem := range result.problems {
		fmt.Fprintf(out, "%s:%d: %s\n", problem.file, problem.line, problem.text)
	}
	fmt.Fprintf(out, "%d statements: %d tested, %d only hand on an error, %d have a reason, %d open\n",
		result.total, result.tested, result.passed, result.explained, result.total-result.tested-result.passed-result.explained)
	return len(result.problems) == 0, nil
}

type problem struct {
	file string
	line int
	text string
}

type report struct {
	total, tested, passed, explained int
	problems                         []problem
}

// check compares the profile with the code that read returns.
func check(profile string, read func(string) ([]byte, error)) (*report, error) {
	files, err := parseProfile(profile)
	if err != nil {
		return nil, err
	}
	result := &report{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		text, err := read(name)
		if err != nil {
			return nil, err
		}
		code, err := parseSource(name, text)
		if err != nil {
			return nil, err
		}
		for piece, tested := range files[name] {
			result.add(name, code, piece, tested)
		}
		for line := range code.reasons {
			if !code.used[line] {
				result.problems = append(result.problems, problem{name, line, "the reason is not needed, the code is tested"})
			}
		}
	}
	slices.SortFunc(result.problems, func(first, second problem) int {
		return cmp.Or(cmp.Compare(first.file, second.file), first.line-second.line)
	})
	return result, nil
}

func (r *report) add(name string, code *source, piece block, tested bool) {
	r.total += piece.statements
	switch {
	case tested:
		r.tested += piece.statements
	case code.explains(piece):
		r.explained += piece.statements
	case code.passesOn(piece):
		r.passed += piece.statements
	default:
		r.problems = append(r.problems, problem{name, piece.from.line, "not tested"})
	}
}
