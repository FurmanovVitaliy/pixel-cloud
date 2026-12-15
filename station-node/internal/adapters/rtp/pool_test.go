package rtp_test

import (
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/rtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeListenersConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "listeners.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

// What reaches the session ports is forwarded to the player, so by default they must
// not accept packets from other machines.
func TestPool_BindsSessionPortsToLoopbackByDefault(t *testing.T) {
	t.Parallel()

	pool := rtp.NewPool(slog.New(slog.DiscardHandler))
	require.NoError(t, pool.Load(context.Background(), writeListenersConfig(t, `{
		"min_udp_port_range": 46100, "max_udp_port_range": 46120,
		"video_read_buffer": 1500, "audio_read_buffer": 1500, "udp_socket_buffer": 262144
	}`)))

	group, err := pool.Take(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Give(context.Background(), group) })

	for _, port := range []int{group.VideoPort(), group.AudioPort()} {
		require.NotZero(t, port)

		// The port is taken on the loopback address...
		_, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		require.Error(t, err, "port %d must be bound on loopback", port)

		// ...and on nothing else: a wildcard bind would have made this fail too.
		for _, ip := range nonLoopbackIPv4(t) {
			conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: port})
			require.NoError(t, err, "port %d must not be bound on %s", port, ip)

			_ = conn.Close()
		}
	}
}

func TestPool_RejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	for name, config := range map[string]string{
		"bind host is not an address": `{"bind_host": "example.com", "min_udp_port_range": 46100,
			"max_udp_port_range": 46120, "video_read_buffer": 1500, "audio_read_buffer": 1500, "udp_socket_buffer": 262144}`,
		"packet buffer truncates rtp": `{"min_udp_port_range": 46100, "max_udp_port_range": 46120,
			"video_read_buffer": 1024, "audio_read_buffer": 1500, "udp_socket_buffer": 262144}`,
		"socket buffer smaller than a packet": `{"min_udp_port_range": 46100, "max_udp_port_range": 46120,
			"video_read_buffer": 1500, "audio_read_buffer": 1500, "udp_socket_buffer": 1000}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := rtp.NewPool(slog.New(slog.DiscardHandler)).Load(context.Background(), writeListenersConfig(t, config))
			assert.ErrorIs(t, err, rtp.ErrInvalidConfig)
		})
	}
}

func nonLoopbackIPv4(t *testing.T) []net.IP {
	t.Helper()

	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)

	var ips []net.IP

	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.To4() == nil {
			continue
		}

		ips = append(ips, ipNet.IP)
	}

	return ips
}
