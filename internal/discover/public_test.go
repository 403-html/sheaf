package discover

import (
	"net"
	"testing"
)

func TestPublicAddress(t *testing.T) {
	for address, want := range map[string]bool{"8.8.8.8": true, "127.0.0.1": false, "10.0.0.1": false, "169.254.169.254": false, "::1": false, "100.64.0.1": false, "::ffff:192.168.0.1": false} {
		if public(net.ParseIP(address)) != want {
			t.Error(address)
		}
	}
}
