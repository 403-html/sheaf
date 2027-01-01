package web

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/403-html/sheaf/internal/groups"
)

// The page and the server send the group as a number, so both must use the same ones.
func TestGroupsAreTheSame(t *testing.T) {
	text, err := os.ReadFile("static/base/values.js")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"SUSPICIOUS": groups.Suspicious, "PROTECTED": groups.Protected, "PATTERNS": groups.Patterned, "MIXED": groups.Leftover,
		"SINGLE": groups.Single, "PEOPLE": groups.People, "SPAM": groups.Spam, "OTHER": groups.Other,
	}
	found := regexp.MustCompile(`(?m)^  ([A-Z]+): (\d+),`).FindAllStringSubmatch(string(text), -1)
	if len(found) != len(want) {
		t.Errorf("the page has %d groups, the server has %d", len(found), len(want))
	}
	for _, group := range found {
		if number, _ := strconv.Atoi(group[2]); number != want[group[1]] {
			t.Errorf("%s is %d in the page and %d on the server", group[1], number, want[group[1]])
		}
	}
}
