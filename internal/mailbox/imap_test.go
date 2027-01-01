package mailbox

import "testing"

func TestParseHeader(t *testing.T) {
	for _, test := range []struct {
		raw, name, addr, subj string
		many                  bool
	}{
		{"From: =?UTF-8?Q?J=C3=BCrgen?= <J@X.de>\r\nSubject: =?ISO-8859-2?Q?has=B3o?=\r\n\r\n", "Jürgen", "j@x.de", "hasło", false},
		{"From: Foo, Inc. <a@b.co>\r\nSubject: one\r\n two\r\n\r\n", "Foo, Inc.", "a@b.co", "one two", false},
		{"From: a@b.co, c@d.co\r\n\r\n", "", "a@b.co", "", true},
		{"From: a@b.co\r\nFrom: c@d.co\r\n\r\n", "", "a@b.co", "", true},
		{"Subject: x\r\n\r\n", "", "", "x", true},
		{"From: no address here\r\n\r\n", "no address here", "", "", true},
		{"no header line\r\n\r\n", "", "", "", true},
	} {
		msg := ParseHeader([]byte(test.raw))
		if msg.FromName != test.name || msg.FromAddr != test.addr || msg.Subject != test.subj || msg.ManyFrom != test.many {
			t.Errorf("%q: %+v", test.raw, msg)
		}
	}
	oneMsg := ParseHeader([]byte("From: a@b.co\r\nAuthentication-Results: mx; dmarc=pass\r\nAuthentication-Results: evil; dmarc=fail\r\nMessage-ID: <1@x>\r\n\r\n"))
	if oneMsg.DMARCFail || oneMsg.MessageID != "1@x" {
		t.Errorf("%+v", oneMsg)
	}
}

func TestSpamMarks(t *testing.T) {
	for host, want := range map[string]bool{
		"X-Spam-Flag: YES": true, "X-Spam-Flag: NO": false, "X-Spam-Status: Yes, score=9.1": true, "X-Spam-Status: No, score=0.1": false,
		"X-Spam-Level: ******": true, "X-Spam-Level: **": false, "X-Rspamd-Action: add header": true, "X-Rspamd-Action: no action": false,
		"X-Forefront-Antispam-Report: CIP:1.2.3.4;SCL:9;": true, "X-Forefront-Antispam-Report: CIP:1.2.3.4;SCL:-1;": false,
		"X-GMX-Antispam: 0 (Mail was not recognized as spam)": false, "X-GMX-Antispam: 5 (x)": true, "X-OVH-SPAMSTATE: VSPAM": true, "X-OVH-SPAMSTATE: OK": false,
		"X-Bogosity: Ham": false, "X-Yandex-Spam: 1": false, "Subject: [SPAM] hi": true,
	} {
		if got := ParseHeader([]byte("From: a@b.co\r\n" + host + "\r\n\r\n")).SpamFlag; got != want {
			t.Errorf("%s: got %v", host, got)
		}
	}
}

func TestSpamNames(t *testing.T) {
	for name, want := range map[string]bool{"Spam": true, "Junk-E-Mail": true, "Spamverdacht": true, "Wiadomości-śmieci": true, "Courrier indésirable": true, "Bulk Mail": true,
		"Kein Spam": false, "not-spam": false, "Archive": false, "Projects": false} {
		if got := spamName.MatchString(name) && !hamName.MatchString(name); got != want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
