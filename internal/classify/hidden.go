package classify

import (
	"strings"

	"golang.org/x/net/publicsuffix"
)

// hiders make an address such as info_at_shop_pl_<random>@… for each hidden sender.
// Nobody else can get an address there. In icloud.com anybody can, so it is not here.
var hiders = map[string]bool{"privaterelay.appleid.com": true, "private.icloud.com": true}

// Sender returns the real sender behind Hide My Email, else the From address.
// Without a passed sender check, the address can be a fake.
func (m *Msg) Sender() string {
	if real := m.Hidden(); real != "" {
		return real
	}
	return m.FromAddr
}

// Hidden returns the real sender only if Apple replaced it, else "".
func (m *Msg) Hidden() string {
	if !m.AuthPass || m.DMARCFail || m.ManyFrom {
		return ""
	}
	return unhide(m.FromAddr)
}

func unhide(addr string) string {
	local, host, _ := strings.Cut(strings.ToLower(addr), "@")
	split := strings.LastIndex(local, "_at_")
	if !hiders[host] || split < 1 {
		return ""
	}
	// One or more random parts follow the domain: drop them until a real ending is last.
	for parts := strings.Split(local[split+4:], "_"); len(parts) > 2; {
		parts = parts[:len(parts)-1]
		dom := strings.Join(parts, ".")
		if _, known := publicsuffix.PublicSuffix(dom); known && !strings.Contains(dom, "..") {
			return local[:split] + "@" + dom
		}
	}
	return ""
}
