package app

import (
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/store"
)

// Sent mail in a folder is no person. In the inbox, it can be a fake.
func TestOwnMail(t *testing.T) {
	accounts := []store.Account{{ID: 1, Kind: "work", FromAddr: "me@demo.example"}}
	inFolder := func(folder string) *classify.Msg {
		return &classify.Msg{Account: 1, Kind: "work", FromAddr: "Me@demo.example", Subject: "Offer", Folder: folder}
	}
	for folder, mine := range map[string]bool{"Client": true, "": false} {
		rows := Build([]*classify.Msg{inFolder(folder)}, nil, nil, accounts, classify.Policy{})
		if len(rows) != 1 || rows[0].Mine != mine || strings.HasPrefix(rows[0].Key, sentKey) != mine {
			t.Fatal(folder, rows[0])
		}
	}
}
