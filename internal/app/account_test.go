package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/store"
)

func TestBadAccounts(t *testing.T) {
	good := store.Account{Kind: "work", Host: "mail.x.example", Port: 993, Security: "tls", Username: "me"}
	if err := checkAccount(good, "secret"); err != nil {
		t.Fatal(err)
	}
	good.Port = 65535
	if err := checkAccount(good, "secret"); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		change func(*store.Account)
		want   string
	}{
		"no server":        {func(account *store.Account) { account.Host = "" }, "required"},
		"no user":          {func(account *store.Account) { account.Username = "" }, "required"},
		"a web address":    {func(account *store.Account) { account.Host = "https://x.example" }, "not valid"},
		"port 0":           {func(account *store.Account) { account.Port = 0 }, "not valid"},
		"a high port":      {func(account *store.Account) { account.Port = 65536 }, "not valid"},
		"no kind":          {func(account *store.Account) { account.Kind = "" }, "work or private"},
		"open connection":  {func(account *store.Account) { account.Security = "none" }, "must use TLS"},
		"open for sending": {func(account *store.Account) { account.SMTPHost, account.SMTPSecurity = "x.example", "none" }, "must use TLS"},
	} {
		account := good
		test.change(&account)
		if err := checkAccount(account, "secret"); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := checkAccount(good, ""); err == nil {
		t.Error("an empty password")
	}
}

func TestFillSending(t *testing.T) {
	account := store.Account{Host: "imap.x.example", Username: "me@x.example"}
	fillSending(&account)
	if account.SMTPHost != "smtp.x.example" || account.SMTPPort != 465 || account.SMTPSecurity != "tls" || account.FromAddr != "me@x.example" {
		t.Error(account)
	}
	own := store.Account{Host: "imap.x.example", Username: "me", SMTPHost: " Out.X.example ", SMTPPort: 587, SMTPSecurity: "starttls"}
	fillSending(&own)
	if own.SMTPHost != "out.x.example" || own.SMTPPort != 587 || own.SMTPSecurity != "starttls" || own.FromAddr != "" {
		t.Error(own)
	}
}

func TestRenameAccount(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	longest := strings.Repeat("ł", maxName)
	for name, want := range map[string]string{"  My \t mail ": "My mail", longest: longest, " ": "", longest + "ł": ""} {
		err := env.a.RenameAccount(1, name)
		if (err == nil) != (want != "") {
			t.Errorf("%q: %v", name, err)
		}
		if acc, _ := env.st.Accounts(); want != "" && acc[0].Name != want {
			t.Errorf("%q: %q", name, acc[0].Name)
		}
	}
	if env.a.RenameAccount(99, "x") == nil {
		t.Error("an unknown account")
	}
}

func TestBadSending(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	good := store.Account{ID: 1, FromAddr: " me@x.example ", SMTPHost: " Out.X.example ", SMTPPort: 65535, SMTPSecurity: "starttls"}
	if err := env.a.SetSending(good); err != nil {
		t.Fatal(err)
	}
	if acc, _ := env.st.Accounts(); acc[0].FromAddr != "me@x.example" || acc[0].SMTPHost != "out.x.example" {
		t.Error(acc[0])
	}
	for name, change := range map[string]func(*store.Account){
		"address":    func(account *store.Account) { account.FromAddr = "me" },
		"no server":  func(account *store.Account) { account.SMTPHost = "" },
		"web":        func(account *store.Account) { account.SMTPHost = "https://x.example" },
		"port 0":     func(account *store.Account) { account.SMTPPort = 0 },
		"high port":  func(account *store.Account) { account.SMTPPort = 65536 },
		"connection": func(account *store.Account) { account.SMTPSecurity = "none" },
	} {
		account := good
		change(&account)
		if env.a.SetSending(account) == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The mail is out, so a missing copy or a draft that stays is only a note.
func TestSentWithoutCopy(t *testing.T) {
	env, smtp := sendSetup(t)
	env.scan()
	acc, _ := env.st.Accounts()
	folders := acc[0].Folders
	for i := range folders {
		if folders[i].Role == "sent" {
			folders[i].Name = "Gone"
		}
	}
	if err := env.st.SaveFolderList(acc[0].ID, folders); err != nil {
		t.Fatal(err)
	}
	sent, err := env.mail(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Hi", Text: "Hello"})
	if got, _ := smtp.Got(); err != nil || sent.Note != "Sent, but no copy in the sent folder" || len(got) != 1 {
		t.Fatal(sent, err, len(got))
	}
}

// A link can hide more than one address, or no address.
func TestLeaveByBadAddress(t *testing.T) {
	env, smtp := sendSetup(t)
	targets := []string{"mailto:a@x.example,b@x.example", "mailto:nobody"}
	for i, target := range targets {
		mail := demo.Mail{From: fmt.Sprintf("news@shop%d.example", i), Subject: "x", Extra: "Authentication-Results: mx; dmarc=pass\r\nList-Unsubscribe: <" + target + ">\r\n"}
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	leaves, err := env.a.Unsubscribable()
	if err != nil || len(leaves) != len(targets) {
		t.Fatal(len(leaves), err)
	}
	for _, leave := range leaves {
		if err := env.a.Unsubscribe(leave.ID, true); err == nil || !strings.Contains(err.Error(), "address is not valid") {
			t.Error(leave.Unsub, err)
		}
	}
	if got, _ := smtp.Got(); len(got) != 0 {
		t.Error("a mail went out:", got)
	}
}
