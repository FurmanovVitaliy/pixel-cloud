package wrtc

import (
	"fmt"
	"net"

	"github.com/pion/transport/v3"
	"github.com/pion/transport/v3/stdnet"
)

// sendBufferBytes is the send buffer asked for the peer's UDP sockets: a whole key frame
// (150-590 KB) fits, and the station keeps reading the session's packets while the frame goes
// out on the air. The kernel caps it at net.core.wmem_max.
const sendBufferBytes = 4 << 20

// bufferedNet is the system's network whose UDP sockets have the larger send buffer.
type bufferedNet struct {
	*stdnet.Net
}

func newBufferedNet() (*bufferedNet, error) {
	n, err := stdnet.NewNet()
	if err != nil {
		return nil, fmt.Errorf("read network interfaces: %w", err)
	}

	return &bufferedNet{Net: n}, nil
}

func (n *bufferedNet) ListenUDP(network string, addr *net.UDPAddr) (transport.UDPConn, error) {
	conn, err := n.Net.ListenUDP(network, addr)
	if err != nil {
		return nil, err
	}

	if udp, ok := conn.(*net.UDPConn); ok {
		// A smaller buffer is no reason to fail: the stream goes as before.
		_ = udp.SetWriteBuffer(sendBufferBytes)
	}

	return conn, nil
}

func (n *bufferedNet) ListenPacket(network, address string) (net.PacketConn, error) {
	conn, err := n.Net.ListenPacket(network, address)
	if err != nil {
		return nil, err
	}

	if udp, ok := conn.(*net.UDPConn); ok {
		_ = udp.SetWriteBuffer(sendBufferBytes)
	}

	return conn, nil
}
