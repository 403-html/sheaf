// Package demo runs a local IMAP server with made-up mail.
package demo

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

const Password = "demo"

// Mail is one made-up mail. Extra holds more header lines.
type Mail struct {
	From, Subject, Extra string
	Folder               string // default INBOX
	Body                 string // content after the header; may start with MIME lines
	Flagged, NoID, Seen  bool
	At                   time.Time
}

type Server struct {
	Port   int
	ln     net.Listener
	mem    *imapmemserver.Server
	users  map[string]*imapmemserver.User
	n      int
	opened atomic.Int64
}

// Logins counts the connections until now.
func (s *Server) Logins() int { return int(s.opened.Load()) }

// Start listens on this machine only.
func Start(caps ...imap.Cap) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	set := imap.CapSet{imap.CapIMAP4rev1: {}}
	for _, c := range caps {
		set[c] = struct{}{}
	}
	s := &Server{Port: ln.Addr().(*net.TCPAddr).Port, ln: ln, mem: imapmemserver.New(), users: map[string]*imapmemserver.User{}}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			s.opened.Add(1)
			return s.mem.NewSession(), nil, nil
		},
		Caps: set, InsecureAuth: true, Logger: log.New(io.Discard, "", 0),
	})
	go srv.Serve(ln)
	return s, nil
}

func (s *Server) Close() { s.ln.Close() }

func (s *Server) AddUser(name string) error {
	u := imapmemserver.NewUser(name, Password)
	s.users[name] = u
	s.mem.AddUser(u)
	return errors.Join(u.Create("INBOX", nil), u.Create("Spam", nil), u.Create("Spamverdacht", nil), u.Create("Kein Spam", nil),
		u.Create("Sent", nil), u.Create("Drafts", nil), u.Create("Trash", nil))
}

// AddFolder creates one more folder.
func (s *Server) AddFolder(user, name string) error { return s.users[user].Create(name, nil) }

func (s *Server) Deliver(user string, m Mail) error {
	s.n++
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: me@example.com\r\nSubject: %s\r\n", m.From, m.Subject)
	if !m.NoID {
		fmt.Fprintf(&b, "Message-ID: <demo-%d@example.com>\r\n", s.n)
	}
	if m.Folder == "" {
		m.Folder = "INBOX"
	}
	if m.Body == "" {
		m.Body = "\r\n" + m.Subject + "\r\n\r\nThis is a made-up mail. Details: https://example.com/item\r\n"
	}
	b.WriteString(m.Extra + m.Body)
	if m.At.IsZero() {
		m.At = time.Now()
	}
	opt := &imap.AppendOptions{Time: m.At}
	if m.Flagged {
		opt.Flags = append(opt.Flags, imap.FlagFlagged)
	}
	if m.Seen {
		opt.Flags = append(opt.Flags, imap.FlagSeen)
	}
	_, err := s.users[user].Append(m.Folder, bytes.NewReader(b.Bytes()), opt)
	return err
}

// Count returns the number of mails in a folder.
func (s *Server) Count(user, folder string) int {
	d, err := s.users[user].Status(folder, &imap.StatusOptions{NumMessages: true})
	if err != nil {
		return 0
	}
	return int(*d.NumMessages)
}

const htmlBody = "MIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + `<div style="max-width:560px;margin:auto">
<h1 style="color:#0b5">Tech Digest</h1><p>Made-up news of the week.</p><img src="https://example.com/pixel.png" alt="Remote picture" width="200" height="40">
<ul><li>Compilers got faster</li><li>A new keyboard layout</li></ul><p><a href="https://example.com/read">Read more</a></p>
<script>document.body.textContent = "SCRIPT RAN"</script></div>`

const fileBody = "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b1\r\n\r\n--b1\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nGuten Tag,\r\n\r\nIhre Rechnung ist im Anhang.\r\n--b1\r\n" +
	"Content-Type: application/pdf; name=\"rechnung.pdf\"\r\nContent-Disposition: attachment; filename=\"rechnung.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\nTWFkZS11cCBmaWxl\r\n--b1--\r\n"

const spamBody = "MIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>You won a made-up prize.</p><a href=\"https://prize.example/out?u=1\">Unsubscribe</a>"

const unsub = "List-Unsubscribe: <https://example.com/u>\r\n"

// Fill delivers about 3,800 mails to two accounts.
func Fill(s *Server) error {
	r := rand.New(rand.NewSource(7))
	pick := func(v ...string) string { return v[r.Intn(len(v))] }
	hash := func() string { return fmt.Sprintf("%07x", r.Intn(1<<28)) }
	now := time.Now()
	var errs []error
	add := func(n int, user string, f func() Mail) {
		for range n {
			m := f()
			m.Seen = r.Intn(10) < 7
			m.Flagged = r.Intn(400) == 0
			m.At = now.Add(-time.Duration(r.Intn(90*24*60)) * time.Minute)
			errs = append(errs, s.Deliver(user, m))
		}
	}
	const w, p = "work@demo", "private@demo"
	for _, u := range []string{w, p} {
		if err := s.AddUser(u); err != nil {
			return err
		}
	}
	gh := "GitHub <notifications@github.com>"
	branch := func() string { return pick("main", "feat/login-form", "fix/date-parser", "release/2.4") }
	add(1100, w, func() Mail {
		return Mail{From: gh, Subject: "[acme/shop] Run passed: CI - " + branch() + " (" + hash() + ")"}
	})
	add(420, w, func() Mail {
		return Mail{From: gh, Subject: "[acme/shop] Run failed: CI - " + branch() + " (" + hash() + ")"}
	})
	add(60, p, func() Mail { return Mail{From: gh, Subject: "[me/dotfiles] Run failed: CI - main (" + hash() + ")"} })
	add(640, w, func() Mail {
		return Mail{From: "Jira <jira@acme.atlassian.net>", Subject: fmt.Sprintf("[JIRA] (SHOP-%d) Status changed to %s", r.Intn(4000), pick("Done", "Review", "Backlog")), Extra: "Auto-Submitted: auto-generated\r\n"}
	})
	add(380, w, func() Mail {
		return Mail{From: "Jenkins <jenkins@ci.acme.example>", Subject: fmt.Sprintf("Nightly build #%d finished in %d min", r.Intn(9000), r.Intn(90))}
	})
	add(260, w, func() Mail {
		return Mail{From: gh, Subject: fmt.Sprintf("Review requested on pull request #%d", r.Intn(3000))}
	})
	for _, u := range []string{w, p} {
		add(90, u, func() Mail {
			return Mail{From: "Tech Digest <newsletter@techdigest.example>", Subject: fmt.Sprintf("Tech Digest weekly issue #%d", r.Intn(300)), Extra: unsub, Body: htmlBody}
		})
	}
	add(300, p, func() Mail {
		return Mail{From: "Allegro <powiadomienia@allegro.pl>", Subject: fmt.Sprintf("Twoje zamówienie nr %d zostało wysłane", r.Intn(1e6)), Extra: unsub}
	})
	add(160, p, func() Mail {
		return Mail{From: "Amazon <versand@amazon.de>", Subject: fmt.Sprintf("Ihre Bestellung %d wurde geliefert", r.Intn(1e6)), Extra: "Auto-Submitted: auto-generated\r\n"}
	})
	add(24, p, func() Mail {
		return Mail{From: "Stadtwerke <rechnung@stadtwerke.example>", Subject: fmt.Sprintf("Ihre Rechnung Nr. %d vom %d.10.2026", r.Intn(1e6), 1+r.Intn(28)), Extra: "Auto-Submitted: auto-generated\r\n", Body: fileBody}
	})
	add(110, p, func() Mail {
		return Mail{From: "LinkedIn <notifications-noreply@linkedin.com>", Subject: fmt.Sprintf("You have %d new profile views", 2+r.Intn(30)), Extra: unsub}
	})
	add(35, p, func() Mail {
		return Mail{From: "GitHub <noreply@github.com>", Subject: fmt.Sprintf("Your login code is %06d", r.Intn(1e6))}
	})
	add(18, w, func() Mail {
		return Mail{From: "Personio <noreply@personio.de>", Subject: "Your payslip for " + pick("October", "November") + " is ready"}
	})
	add(14, p, func() Mail {
		return Mail{From: "mBank <kontakt@mbank.pl>", Subject: fmt.Sprintf("Wyciąg z rachunku %d/2026", 1+r.Intn(12)), Extra: "Auto-Submitted: auto-generated\r\n"}
	})
	add(34, w, func() Mail {
		return Mail{From: pick("Anna Kowalska <anna@acme.example>", "Ben Meyer <ben@acme.example>"), Subject: pick("Re: Release plan", "Lunch on Friday?", "Question about the date parser"),
			Extra: "Cc: Work <work@demo.example>, Ola <ola@friends.example>, Tom <tom@acme.example>\r\nReturn-Path: <bounce@mail.acme.example>\r\nDKIM-Signature: v=1; a=rsa-sha256; d=acme.example; s=k1; b=x\r\nAuthentication-Results: mx.demo; spf=pass; dkim=pass; dmarc=pass\r\n"}
	})
	// Answers of the user, so some mails have a conversation.
	for i := range 6 {
		errs = append(errs, s.Deliver(w, Mail{Folder: "Sent", From: "Me <work@demo.example>", Subject: "Re: Question", Seen: true, At: now.Add(-time.Hour),
			Extra: fmt.Sprintf("References: <demo-%d@example.com>\r\n", s.n-2*i)}))
	}
	add(12, p, func() Mail {
		return Mail{From: "Ola <ola@friends.example>", Subject: pick("Weekend in the mountains", "Photos")}
	})
	add(3, p, func() Mail {
		return Mail{From: "PayPal <service@paypa1.com>", Subject: "Your account is limited", Extra: "Reply-To: help@collect.example\r\nReturn-Path: <x@collect.example>\r\nAuthentication-Results: mx.demo; spf=softfail; dmarc=fail\r\n"}
	})
	add(1, w, func() Mail {
		return Mail{From: "GitHub <notifications@githud.com>", Subject: "Confirm your repository access"}
	})
	add(6, p, func() Mail {
		return Mail{Folder: "Spam", From: "Lucky Prize <win@prize.example>", Subject: pick("You won!", "Claim your prize now"), Extra: "X-Spam-Flag: YES\r\n", Body: spamBody}
	})
	add(5, p, func() Mail {
		return Mail{Folder: "Spam", From: "Shoe Shop <news@shoes.example>", Subject: fmt.Sprintf("Sale number %d starts now", r.Intn(90)),
			Extra: "Authentication-Results: mx.demo; dmarc=pass\r\nList-Unsubscribe: <mailto:leave@shoes.example?subject=leave>\r\n"}
	})
	add(3, w, func() Mail {
		return Mail{Folder: "Trash", From: "Anna Kowalska <anna@acme.example>", Subject: "Old plan"}
	})
	add(1, p, func() Mail {
		return Mail{Folder: "Spam", From: "Ola <ola@friends.example>", Subject: "Photos from the trip"}
	})
	add(2, w, func() Mail {
		return Mail{Folder: "Spamverdacht", From: "Microsoft <team@micros0ft.com>", Subject: "Mailbox is full"}
	})
	// The provider sorts some mail into folders before we see it.
	errs = append(errs, s.AddFolder(p, "KSIAZKI"), s.AddFolder(p, "Teczka/Zakupy"))
	add(3, p, func() Mail {
		return Mail{Folder: "KSIAZKI", From: "Ola <ola@friends.example>", Subject: pick("Keys for the flat", "Zażółć gęślą jaźń")}
	})
	add(12, p, func() Mail {
		return Mail{Folder: "Teczka/Zakupy", From: "Allegro <powiadomienia@allegro.pl>", Subject: fmt.Sprintf("Twoje zamówienie nr %d zostało wysłane", r.Intn(1e6)), Extra: unsub}
	})
	add(1, p, func() Mail {
		return Mail{From: "Parcel Desk <desk@parcels.example>", Subject: "Your parcel waits",
			Body: "MIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Pay the made-up fee.</p><a href=\"https://click.example/?to=https%3A%2F%2Fpay.bad-parcel.example%2F1\">Pay now</a>"}
	})
	add(2, p, func() Mail {
		return Mail{From: "Tea Shop <info_at_teashop_example_com_kx7q2vw9_b41f0c2d@private.icloud.com>", Subject: pick("Your tea is ready", "New green tea"), Extra: "Authentication-Results: mx.demo; dmarc=pass\r\n"}
	})
	i := 0
	odd := []string{"Maintenance window", "New office plants", "Printer on floor two moved", "Parking garage closed", "Fire drill tomorrow"}
	add(len(odd), w, func() Mail { i++; return Mail{From: "Facility <no-reply@facility.example>", Subject: odd[i-1]} })
	add(1, p, func() Mail {
		return Mail{From: "Airline <no-reply@airline.example>", Subject: "Thank you for flying with us"}
	})
	return errors.Join(errs...)
}
