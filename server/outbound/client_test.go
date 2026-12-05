package outbound

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRejectP256Certificate(t *testing.T) {
	client, server, logs := endpoint(t, elliptic.P256(), tls.VersionTLS13, tls.CurveP384)
	resp, err := client.Get(server.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("P-256 certificate was accepted")
	}
	if !strings.Contains(err.Error(), "certificate chain uses an elliptic curve below 384 bits") {
		t.Fatalf("unexpected error: %v", err)
	}
	if message := awaitLog(t, logs); !strings.Contains(message, "bad certificate") {
		t.Fatalf("unexpected server log: %s", message)
	}
}

type handshakeLog chan string

func (messages handshakeLog) Write(p []byte) (int, error) {
	messages <- string(p)
	return len(p), nil
}

func awaitLog(t *testing.T, messages handshakeLog) string {
	t.Helper()
	select {
	case message := <-messages:
		return message
	case <-time.After(5 * time.Second):
		t.Fatal("server did not log the rejected handshake")
		return ""
	}
}

func endpoint(t *testing.T, curve elliptic.Curve, version uint16, group tls.CurveID) (*http.Client, *httptest.Server, handshakeLog) {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "TLS test"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:    x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	logs := make(handshakeLog, 10)
	server.Config.ErrorLog = log.New(logs, "", 0)
	server.TLS = &tls.Config{MinVersion: version, MaxVersion: version, CurvePreferences: []tls.CurveID{group}, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	client := NewClient()
	client.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
	t.Cleanup(client.CloseIdleConnections)
	return client, server, logs
}
