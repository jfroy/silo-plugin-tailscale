package tailscale

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGeoClientIdentity(t *testing.T) {
	roots := x509.NewCertPool()
	issue := func(name string) tls.Certificate {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{name}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, pub, priv)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		roots.AddCert(cert)
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
	}
	good, bad := issue("tracearr-peer-geo"), issue("another-service")
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	srv.TLS = geoTLS(roots, t.TempDir()+"/")
	// httptest supplies its own server keypair.
	srv.TLS.GetCertificate = nil
	srv.StartTLS()
	defer srv.Close()
	for _, tc := range []struct {
		name  string
		certs []tls.Certificate
		ok    bool
	}{
		{"missing", nil, false}, {"wrong SAN", []tls.Certificate{bad}, false}, {"Tracearr", []tls.Certificate{good}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := srv.Client().Transport.(*http.Transport).Clone()
			defer tr.CloseIdleConnections()
			tr.TLSClientConfig.Certificates = tc.certs
			client := &http.Client{Transport: tr, Timeout: 2 * time.Second}
			res, err := client.Get(srv.URL)
			if err == nil {
				res.Body.Close()
			}
			if (err == nil) != tc.ok {
				t.Fatalf("unexpected mTLS result: %v", err)
			}
		})
	}
}
