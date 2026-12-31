package classify

import "testing"

func TestHidden(t *testing.T) {
	for in, want := range map[string]string{
		"info_at_shop_pl_ab12cd34@privaterelay.appleid.com":              "info@shop.pl",
		"info_at_my-shop_co_uk_ab12cd34_9f8e7d6c@private.icloud.com":     "info@my-shop.co.uk",
		"no-reply_at_paypal_com_at_evil_com_ab12cd34@private.icloud.com": "no-reply_at_paypal_com@evil.com",
		"security_at_paypal_com_ab12cd34@icloud.com":                     "", // anybody can take this address
		"info_at_shop_pl_ab12cd34@private.icloud.com.evil.com":           "",
		"ab12cd34@privaterelay.appleid.com":                              "",
		"a_at_b@private.icloud.com":                                      "",
		"anna@shop.pl":                                                   "",
	} {
		if got := unhide(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	m := &Msg{FromName: "PayPal", FromAddr: "service_at_paypal_com_ab12cd34@private.icloud.com", AuthPass: true}
	k := NewKnown(nil, nil)
	if why := k.Suspicious(m); len(why) > 0 {
		t.Error("a real brand behind a hidden address:", why)
	}
	m.FromAddr = "service_at_pay-pal-login_com_ab12cd34@private.icloud.com"
	if len(k.Suspicious(m)) == 0 {
		t.Error("a fake brand behind a hidden address must show")
	}
	m.AuthPass = false
	if m.Sender() != m.FromAddr {
		t.Error("without a sender check, the name in the address proves nothing")
	}
	m.AuthPass = true
	if !hits([]string{"pay-pal-login.com"}, m) || !hits([]string{"private.icloud.com"}, m) {
		t.Error("a list must find both addresses")
	}
}
