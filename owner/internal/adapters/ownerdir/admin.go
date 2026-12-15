package ownerdir

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"path/filepath"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// AdminConn is an mTLS gRPC connection to an admin listener on the VPS's loopback,
// reached through an SSH forward or directly in development.
type AdminConn struct {
	Conn        *grpc.ClientConn
	forwardDone <-chan struct{}
	stop        context.CancelFunc
}

// DialAdmin connects to port on the VPS's loopback via an SSH forward to socket in the
// private directory, or directly to devAddr when non-empty.
func (d *Dir) DialAdmin(port int, devAddr, socket string) (AdminConn, error) {
	certPEM, keyPEM, caPEM, err := d.PanelCert()
	if err != nil {
		return AdminConn{}, err
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return AdminConn{}, err
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return AdminConn{}, errors.New("the owner's CA is damaged")
	}

	creds := credentials.NewTLS(&tls.Config{Certificates: []tls.Certificate{cert}, RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13})

	c := AdminConn{stop: func() {}}

	target := devAddr
	if target == "" {
		sh, shErr := d.VPS()
		if shErr != nil {
			return AdminConn{}, shErr
		}

		dir, dirErr := ssh.PrivateDir()
		if dirErr != nil {
			return AdminConn{}, dirErr
		}

		path := filepath.Join(dir, socket)

		forwardCtx, stop := context.WithCancel(context.Background())
		if c.forwardDone, err = sh.Forward(forwardCtx, path, port); err != nil {
			stop()
			return AdminConn{}, err
		}

		c.stop, target = stop, "unix://"+path
	}

	if c.Conn, err = grpc.NewClient(target, grpc.WithTransportCredentials(creds)); err != nil { //coverage:ignore // grpc.NewClient only parses target and credentials
		c.stop()
		return AdminConn{}, err
	}

	return c, nil
}

// Alive reports whether the underlying SSH forward (if any) is still running.
func (c AdminConn) Alive() bool {
	if c.forwardDone == nil {
		return true
	}

	select {
	case <-c.forwardDone:
		return false
	default:
		return true
	}
}

// Close closes the gRPC connection and stops any SSH forward.
func (c AdminConn) Close() error {
	err := c.Conn.Close()
	c.stop()

	return err
}
