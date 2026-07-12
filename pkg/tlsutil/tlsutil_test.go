package tlsutil

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"
)

func TestGenerateSelfSignedTLSConfig(t *testing.T) {
	tu := New()
	cfg, err := tu.GenerateSelfSignedTLSConfig()
	if err != nil {
		t.Fatalf("GenerateSelfSignedTLSConfig() error: %v", err)
	}
	if len(cfg.Certificates) != 1 {
		t.Fatalf("expected 1 certificate, got %d", len(cfg.Certificates))
	}
}

func TestCertHasExpectedSANs(t *testing.T) {
	tu := New()
	cfg, err := tu.GenerateSelfSignedTLSConfig()
	if err != nil {
		t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatalf("ParseCertificate: %v", err)
	}

	foundIP := false
	for _, ip := range leaf.IPAddresses {
		if ip.Equal(net.IPv4(127, 0, 0, 1)) {
			foundIP = true
		}
	}
	if !foundIP {
		t.Error("certificate missing 127.0.0.1 IP SAN")
	}

	foundDNS := false
	for _, name := range leaf.DNSNames {
		if name == "localhost" {
			foundDNS = true
		}
	}
	if !foundDNS {
		t.Error("certificate missing localhost DNS SAN")
	}
}

func TestTLSConfigUsable(t *testing.T) {
	tu := New()
	cfg, err := tu.GenerateSelfSignedTLSConfig()
	if err != nil {
		t.Fatal(err)
	}

	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatalf("tls.Listen failed: %v", err)
	}
	ln.Close()
}
