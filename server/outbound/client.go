package outbound

import (
	"crypto/ecdsa"
	"crypto/tls"
	"fmt"
	"net/http"
	"time"
)

func NewClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{
			tls.X25519MLKEM768, tls.CurveP384, tls.CurveP521,
		},
		VerifyConnection: func(state tls.ConnectionState) error {
			for _, chain := range state.VerifiedChains {
				allowed := true
				for _, certificate := range chain {
					if key, ok := certificate.PublicKey.(*ecdsa.PublicKey); ok && key.Curve.Params().BitSize < 384 {
						allowed = false
						break
					}
				}
				if allowed {
					return nil
				}
			}
			return fmt.Errorf("certificate chain uses an elliptic curve below 384 bits")
		},
	}
	return &http.Client{Transport: transport, Timeout: 30 * time.Second}
}
