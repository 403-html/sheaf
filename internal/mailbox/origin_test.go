package mailbox

import (
	"fmt"
	"strings"
	"testing"
)

func TestOrigin(t *testing.T) {
	body := ParseBody([]byte(strings.ReplaceAll(`Return-Path: <b+1@Bounce.shop.example>
Authentication-Results: mx.example (id dmarc=pass); spf=softfail (x) smtp.mailfrom=b; dkim=pass header.d=shop.example;
 dmarc=fail action=none
Authentication-Results: evil.example; dmarc=pass
DKIM-Signature: v=1; a=rsa-sha256; bh=abc; d=shop.example; s=k; b=zzz
DKIM-Signature: v=1; d=shop.example; b=yyy
DKIM-Signature: v=1; d=sender.example; b=yyy
List-Id: =?utf-8?q?Caf=C3=A9?= <news.shop.example>
Message-Id: <1@x>
From: a@shop.example

Hi
`, "\n", "\r\n")))
	if got, want := fmt.Sprint(body.Origin), "{<1@x> bounce.shop.example [shop.example sender.example] Café <news.shop.example> [{SPF softfail} {DKIM pass} {DMARC fail}] mx.example}"; got != want {
		t.Fatalf("%s\n%s", got, want)
	}
	if origin := ParseBody([]byte("From: a@b\r\n\r\nHi")).Origin; origin.CheckedBy != "" || origin.Checks == nil || origin.SignedBy == nil {
		t.Fatal(origin)
	}
}
