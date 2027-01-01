package web

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestPublicRefusesEveryPrivateAddress(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "172.31.255.1", "192.168.1.1", "100.64.0.1", "169.254.169.254", "0.0.0.0", "0.1.2.3",
		"192.0.0.8", "198.18.0.1", "224.0.0.1", "255.255.255.255", "::", "::1", "fc00::1", "fd12::1", "fe80::1", "ff02::1", "::ffff:10.0.0.1", "64:ff9b::a00:1", "2002:a00:1::"} {
		if Public(netip.MustParseAddr(ip)) {
			t.Errorf("%s counted as public", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "93.184.216.34", "2606:4700::1111"} {
		if !Public(netip.MustParseAddr(ip)) {
			t.Errorf("%s counted as private", ip)
		}
	}
}

// A page, or a redirect, must not reach into the server or the office.
func TestTheReaderNeverConnectsToALocalAddress(t *testing.T) {
	reached := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }))
	defer srv.Close()
	if text, ok := New("").read(t.Context(), srv.URL); ok || reached {
		t.Fatal("read", text, "reached", reached)
	}
}

// Checked at the moment of connecting, so a public name that points inside is
// refused too.
func TestAConnectionIsCheckedByItsAddress(t *testing.T) {
	for address, allowed := range map[string]bool{
		"127.0.0.1:80": false, "192.168.1.1:443": false, "[::1]:443": false, "1.1.1.1:443": true, "1.1.1.1:80": true, "1.1.1.1:22": false,
	} {
		if err := allow("tcp", address, nil); (err == nil) != allowed {
			t.Errorf("%s: %v", address, err)
		}
	}
}
