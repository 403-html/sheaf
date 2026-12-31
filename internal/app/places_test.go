package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/demo"
)

func TestPlace(t *testing.T) {
	e := setup(t)
	base := time.Now().Add(-100 * time.Hour)
	for i := range 130 {
		for k, user := range []string{"work", "private"} {
			if user == "private" && i >= 20 {
				continue
			}
			at := base.Add(time.Duration(i)*20*time.Minute + time.Duration(k)*time.Minute)
			if err := e.srv.Deliver(user, demo.Mail{Folder: "Sent", From: "me@x.example", Subject: fmt.Sprint(user, " ", i), At: at}); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.scan()
	seen, from, last := map[int64]bool{}, map[int64]int{}, int64(1<<62)
	for _, want := range []int{100, 50, 0} {
		p, err := e.a.Place("sent", 0, "", from)
		if err != nil || p.Total != 150 || len(p.Items) != want || len(p.Errors) > 0 {
			t.Fatal(want, p, err)
		}
		for _, it := range p.Items {
			if seen[it.ID] || it.Date > last || !it.Mine {
				t.Fatal("twice, or not in order", *it)
			}
			seen[it.ID], last = true, it.Date
			from[it.Account]++
		}
	}
	if from[1] != 130 || from[2] != 20 {
		t.Fatal(from)
	}
	if p, err := e.a.Place("sent", 2, "", nil); err != nil || p.Total != 20 {
		t.Fatal(p, err)
	}
	if p, err := e.a.Place("sent", 0, "private 19", nil); err != nil || p.Total != 1 {
		t.Fatal(p, err)
	}
	if _, err := e.a.Place("spam", 0, "", nil); err == nil {
		t.Fatal("unknown place")
	}
}
