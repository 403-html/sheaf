package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/demo"
)

func TestPlace(t *testing.T) {
	env := setup(t)
	base := time.Now().Add(-100 * time.Hour)
	for i := range 130 {
		for index, user := range []string{"work", "private"} {
			if user == "private" && i >= 20 {
				continue
			}
			now := base.Add(time.Duration(i)*20*time.Minute + time.Duration(index)*time.Minute)
			if err := env.srv.Deliver(user, demo.Mail{Folder: "Sent", From: "me@x.example", Subject: fmt.Sprint(user, " ", i), At: now}); err != nil {
				t.Fatal(err)
			}
		}
	}
	env.scan()
	seen, from, last := map[int64]bool{}, map[int64]int{}, int64(1<<62)
	for _, want := range []int{100, 50, 0} {
		found, err := env.a.Place("sent", 0, "", from)
		if err != nil || found.Total != 150 || len(found.Items) != want || len(found.Errors) > 0 {
			t.Fatal(want, found, err)
		}
		for _, item := range found.Items {
			if seen[item.ID] || item.Date > last || !item.Mine {
				t.Fatal("twice, or not in order", *item)
			}
			seen[item.ID], last = true, item.Date
			from[item.Account]++
		}
	}
	if from[1] != 130 || from[2] != 20 {
		t.Fatal(from)
	}
	if found, err := env.a.Place("sent", 2, "", nil); err != nil || found.Total != 20 {
		t.Fatal(found, err)
	}
	if found, err := env.a.Place("sent", 0, "private 19", nil); err != nil || found.Total != 1 {
		t.Fatal(found, err)
	}
	if _, err := env.a.Place("spam", 0, "", nil); err == nil {
		t.Fatal("unknown place")
	}
}
