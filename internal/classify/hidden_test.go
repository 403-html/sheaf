package classify

import "testing"

func TestHidden(t *testing.T) {
	for text, want := range map[string]string{
		"info_at_shop_pl_ab12cd34@privaterelay.appleid.com":              "info@shop.pl",
		"info_at_my-shop_co_uk_ab12cd34_9f8e7d6c@private.icloud.com":     "info@my-shop.co.uk",
		"no-reply_at_paypal_com_at_evil_com_ab12cd34@private.icloud.com": "no-reply_at_paypal_com@evil.com",
		"security_at_paypal_com_ab12cd34@icloud.com":                     "", // anybody can take this address
		"info_at_shop_pl_ab12cd34@private.icloud.com.evil.com":           "",
		"ab12cd34@privaterelay.appleid.com":                              "",
		"a_at_b@private.icloud.com":                                      "",
		"anna@shop.pl":                                                   "",
	} {
		if got := unhide(text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	msg := &Msg{FromName: "PayPal", FromAddr: "service_at_paypal_com_ab12cd34@private.icloud.com", AuthPass: true}
	known := NewKnown(nil, nil)
	if why := known.Suspicious(msg); len(why) > 0 {
		t.Error("a real brand behind a hidden address:", why)
	}
	msg.FromAddr = "service_at_pay-pal-login_com_ab12cd34@private.icloud.com"
	if len(known.Suspicious(msg)) == 0 {
		t.Error("a fake brand behind a hidden address must show")
	}
	msg.AuthPass = false
	if msg.Sender() != msg.FromAddr {
		t.Error("without a sender check, the name in the address proves nothing")
	}
	msg.AuthPass = true
	if !hits([]string{"pay-pal-login.com"}, msg) || !hits([]string{"private.icloud.com"}, msg) {
		t.Error("a list must find both addresses")
	}
}
