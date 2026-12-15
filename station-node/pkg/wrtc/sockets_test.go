package wrtc

import (
	"net"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sendBuffer(t *testing.T, conn any) int {
	t.Helper()

	raw, ok := conn.(syscall.Conn)
	require.True(t, ok)

	sc, err := raw.SyscallConn()
	require.NoError(t, err)

	var size int

	require.NoError(t, sc.Control(func(fd uintptr) {
		size, err = syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_SNDBUF)
	}))
	require.NoError(t, err)

	return size
}

// A key frame is 150-590 KB and the system's default send buffer ~208 KB: the station stopped
// reading the session's packets until the frame was on the air, and the container's relay
// dropped them ("for want of room at the station").
func TestBufferedNet_GivesSocketsALargerSendBuffer(t *testing.T) {
	t.Parallel()

	plain, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = plain.Close() })

	n, err := newBufferedNet()
	require.NoError(t, err)

	udp, err := n.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = udp.Close() })
	assert.Greater(t, sendBuffer(t, udp), sendBuffer(t, plain))

	packet, err := n.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = packet.Close() })
	assert.Greater(t, sendBuffer(t, packet), sendBuffer(t, plain))
}
