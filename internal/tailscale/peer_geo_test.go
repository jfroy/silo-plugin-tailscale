package tailscale

import (
	"net/http/httptest"
	"net/netip"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
	"testing"
)

func TestGeoTracksCurrentPath(t *testing.T) {
	p := &ipnstate.PeerStatus{Online: true, Active: true, Relay: "sea", TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.5.1"), netip.MustParseAddr("fd7a:115c:a1e0::1")}, Addrs: []string{"8.8.8.8:53"}}
	st := &ipnstate.Status{BackendState: "Running", Peer: map[key.NodePublic]*ipnstate.PeerStatus{{}: p}}
	handler := geoHandler(&fakeOverlay{current: st})
	check := func(overlay, expected string) {
		t.Helper()
		req := httptest.NewRequest("GET", "/v1/peer", nil)
		req.Header.Set("X-Overlay-IP", overlay)
		w := httptest.NewRecorder()
		handler(w, req)
		code := 200
		if expected == "" {
			code = 204
		}
		if w.Code != code || w.Header().Get("X-Direct-IP") != expected {
			t.Errorf("path %q got %d %v, want %q", p.CurAddr, w.Code, w.Header(), expected)
		}
	}
	const ip = "100.64.5.1"
	p.CurAddr = "1.1.1.1:123"
	check(ip, "1.1.1.1")
	check("100.64.5.2", "")
	p.CurAddr = "[2606:4700:4700::1111]:123"
	check(ip, "2606:4700:4700::1111")
	check("fd7a:115c:a1e0::1", "2606:4700:4700::1111")
	p.PeerRelay = "relay"
	check(ip, "")
	p.PeerRelay = ""
	for _, addr := range []string{"", "bad", "127.0.0.1:22", "192.168.1.1:1", "100.64.0.2:9", "[fe80::1]:1"} {
		p.CurAddr = addr
		check(ip, "")
	}
	p.CurAddr = "1.1.1.1:123"
	p.Active = false
	check(ip, "")
}
