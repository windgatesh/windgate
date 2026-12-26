package rdpx

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/casvisor/gordp/tpkt"
	"github.com/casvisor/gordp/x224"
)

const handshakeTimeout = 15 * time.Second

type Dialer func(ctx context.Context, address string) (net.Conn, error)

func DialTCP(ctx context.Context, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: handshakeTimeout}
	return dialer.DialContext(ctx, "tcp", address)
}

func Fingerprint(ctx context.Context, address string, dial Dialer) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	conn, err := dial(ctx, address)

	if err != nil {
		return "", err
	}

	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	conn.SetDeadline(time.Now().Add(handshakeTimeout))

	layer := x224.New(tpkt.New(conn))

	if err := layer.Connect(x224.ProtocolHybrid | x224.ProtocolSSL); err != nil {
		return "", err
	}

	if layer.SelectedProtocol&(x224.ProtocolSSL|x224.ProtocolHybrid|x224.ProtocolHybridEx) == 0 {
		return "", x224.ErrStandardRDPSecurity
	}

	secure := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12})

	if err := secure.HandshakeContext(ctx); err != nil {
		return "", fmt.Errorf("tls handshake: %w", err)
	}

	certificates := secure.ConnectionState().PeerCertificates

	if len(certificates) == 0 {
		return "", errors.New("the server sent no certificate")
	}

	sum := sha256.Sum256(certificates[0].Raw)
	return hex.EncodeToString(sum[:]), nil
}
