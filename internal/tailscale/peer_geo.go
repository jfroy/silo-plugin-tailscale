package tailscale

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/tsaddr"
)

// Only the current direct path describes the peer. Relay is also populated
// on direct connections, and Addrs may include obsolete or private candidates.
func directAddress(st *ipnstate.Status, overlay netip.Addr) netip.Addr {
	if st == nil || st.BackendState != "Running" || !tsaddr.IsTailscaleIP(overlay) {
		return netip.Addr{}
	}
	for _, p := range st.Peer {
		if p == nil || !slices.Contains(p.TailscaleIPs, overlay) {
			continue
		}
		if p.Expired || !p.Active || !p.Online || p.PeerRelay != "" {
			break
		}
		ap, err := netip.ParseAddrPort(p.CurAddr)
		ip := ap.Addr().Unmap()
		if err != nil || ap.Port() == 0 || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || tsaddr.IsTailscaleIP(ip) {
			break
		}
		return ip
	}
	return netip.Addr{}
}

const geoDir = "/etc/silo-peer-geo/"

// The host filters plugin environment variables. Mounting the dedicated
// certificate directory opts in. Keep this listener off the overlay proxy.
func serveGeo(source identitySource) (func(), error) {
	ca, err := os.ReadFile(geoDir + "ca.crt")
	if errors.Is(err, os.ErrNotExist) {
		return func() {}, nil
	}
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("invalid peer geo CA")
	}
	config := geoTLS(roots, geoDir)
	ln, err := net.Listen("tcp", ":9444")
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: geoHandler(source), ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second, IdleTimeout: 10 * time.Second}
	go server.Serve(tls.NewListener(ln, config))
	return func() { _ = server.Close() }, nil
}

func geoHandler(source identitySource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ip, err := netip.ParseAddr(r.Header.Get("X-Overlay-IP"))
		if r.Method != "GET" || r.URL.Path != "/v1/peer" || err != nil || !tsaddr.IsTailscaleIP(ip) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		st, err := source.PeerStatus(ctx)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		addr := directAddress(st, ip.Unmap())
		if !addr.IsValid() {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("X-Direct-IP", addr.String())
		w.WriteHeader(http.StatusOK)
	}
}

func geoTLS(roots *x509.CertPool, dir string) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			cert, err := tls.LoadX509KeyPair(dir+"tls.crt", dir+"tls.key")
			return &cert, err
		},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if !slices.Contains(cs.PeerCertificates[0].DNSNames, "tracearr-peer-geo") {
				return errors.New("unexpected peer geo client")
			}
			return nil
		}}
}
