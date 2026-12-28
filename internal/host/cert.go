package host

import (
	"crypto/tls"

	"gatepath/internal/transport"
)

func certificate(o ServeOptions) (tls.Certificate, string, error) {
	if o.Cert != "" {
		c, err := tls.LoadX509KeyPair(o.Cert, o.Key)
		return c, "", err
	}
	return transport.SelfSigned()
}
