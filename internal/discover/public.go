package discover

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

const (
	webTime = 20 * time.Second // for an unsubscribe request
)

// PublicClient refuses private addresses, also after a redirect.
func PublicClient(local bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		target := net.ParseIP(host)
		if err != nil || !local && !public(target) {
			return errors.New("the address is not on the public internet")
		}
		return nil
	}}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second, DisableKeepAlives: true}
	return &http.Client{Timeout: webTime, Transport: transport}
}

func public(address net.IP) bool {
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return address != nil && address.IsGlobalUnicast() && !address.IsPrivate() && !address.IsLoopback() && !address.IsLinkLocalUnicast() && !cgnat.Contains(address)
}
