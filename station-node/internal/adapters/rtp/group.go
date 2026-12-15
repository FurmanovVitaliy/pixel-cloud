package rtp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Predefined read timeout constants for common streaming scenarios.
const (
	// NoTimeout means blocking reads - best for dedicated streaming goroutines.
	NoTimeout = time.Duration(0)

	// FastStreamingTimeout for high-frequency gaming streams (60+ FPS).
	FastStreamingTimeout = 16 * time.Millisecond // ~60 FPS

	// NormalStreamingTimeout for standard gaming streams (30 FPS).
	NormalStreamingTimeout = 33 * time.Millisecond // ~30 FPS

	// SlowStreamingTimeout for low-latency applications with less frequent data.
	SlowStreamingTimeout = 100 * time.Millisecond

	// ResponsiveTimeout for interactive applications needing quick response.
	ResponsiveTimeout = 50 * time.Millisecond
)

// Buffer pool for UDP reads to reduce GC pressure.
// 65536 is the default MTU size for UDP.
var bufferPool = sync.Pool{
	New: func() any {
		return make([]byte, 0, 65536) // Pre-allocate with capacity for jumbo frames
	},
}

// StreamingMetrics holds performance metrics for streaming operations.
type StreamingMetrics struct {
	PacketsRead    atomic.Uint64 // Total packets successfully read
	PacketsDropped atomic.Uint64 // Packets dropped due to timeouts
	BytesRead      atomic.Uint64 // Total bytes read
	ReadErrors     atomic.Uint64 // Total read errors (excluding timeouts)
	AvgPacketSize  atomic.Uint64 // Moving average of packet size
	LastReadTime   atomic.Int64  // Unix nano timestamp of last successful read
}

// Config configures the session's listeners.
type Config struct {
	// BindHost is the address the session ports listen on. Whatever reaches these ports
	// is forwarded to the player, so they must not be open to other machines; the
	// default is the loopback address. session.rtp_host must point to the same address.
	BindHost        string `json:"bind_host"`
	MinUDPPortRange int    `json:"min_udp_port_range"`
	MaxUDPPortRange int    `json:"max_udp_port_range"`
	// VideoReadBuffer and AudioReadBuffer are the size of one read, that is the
	// largest RTP packet that is not truncated.
	VideoReadBuffer int `json:"video_read_buffer"`
	AudioReadBuffer int `json:"audio_read_buffer"`
	// SocketBuffer is the kernel receive buffer of each UDP socket. It has to hold a
	// whole keyframe, which arrives as one burst of packets.
	SocketBuffer int           `json:"udp_socket_buffer"`
	ReadTimeout  time.Duration `json:"read_timeout"`
}

// GroupData represents the data for a listener group.
type GroupData struct {
	VideoUDPConn    *net.UDPConn
	AudioUDPConn    *net.UDPConn
	ReservedTCPPort *net.TCPListener
	VideoBufferSize int
	AudioBufferSize int
	ReadTimeout     time.Duration // Optional: if 0, uses default behavior
	// SocketBuffer is the kernel receive buffer of each socket the group reads.
	SocketBuffer int
}

// Group represents a listener group.
type Group struct {
	videoUDPReader  *net.UDPConn
	audioUDPReader  *net.UDPConn
	reservedTCPPort *net.TCPListener
	videoBufferSize int
	audioBufferSize int
	readTimeout     time.Duration // Configurable read timeout
	socketBuffer    int

	// The unix datagram sockets a session container without network sends its RTP to; while they
	// are set the group reads them instead of its UDP ports.
	unixMu    sync.Mutex
	unixDir   string
	videoUnix *net.UnixConn
	audioUnix *net.UnixConn

	// Performance metrics
	videoMetrics StreamingMetrics
	audioMetrics StreamingMetrics
}

// NewGroup makes a group of the sockets in data.
func NewGroup(data GroupData) *Group {
	return &Group{
		videoUDPReader:  data.VideoUDPConn,
		audioUDPReader:  data.AudioUDPConn,
		reservedTCPPort: data.ReservedTCPPort,
		videoBufferSize: data.VideoBufferSize,
		audioBufferSize: data.AudioBufferSize,
		readTimeout:     data.ReadTimeout,
		socketBuffer:    data.SocketBuffer,
	}
}

// The sockets ListenOnUnixSockets binds in its directory.
const (
	VideoSocketName = "video.sock"
	AudioSocketName = "audio.sock"
)

// maxUnixSocketPath is the longest path a unix socket can be bound at on Linux.
const maxUnixSocketPath = 107

// unixSocketPerm lets the group of the directory, the game's, send to the sockets.
const unixSocketPerm = 0o660

// ListenOnUnixSockets binds the video and audio sockets in dir, which must exist, and makes
// the group read them instead of its UDP ports: the session container has no network and
// sends its RTP through dir mounted into it. CloseUnixSockets undoes it.
func (lg *Group) ListenOnUnixSockets(dir string) error {
	lg.unixMu.Lock()
	defer lg.unixMu.Unlock()

	if lg.videoUnix != nil {
		return errors.New("the listener group already reads unix sockets")
	}

	video, err := listenUnixgram(filepath.Join(dir, VideoSocketName), lg.socketBuffer)
	if err != nil {
		return err
	}

	audio, err := listenUnixgram(filepath.Join(dir, AudioSocketName), lg.socketBuffer)
	if err != nil {
		_ = video.Close()
		return err
	}

	lg.unixDir, lg.videoUnix, lg.audioUnix = dir, video, audio

	return nil
}

func listenUnixgram(path string, socketBuffer int) (*net.UnixConn, error) {
	if len(path) > maxUnixSocketPath {
		return nil, fmt.Errorf("unix socket path %q is longer than %d bytes", path, maxUnixSocketPath)
	}

	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return nil, err
	}

	if socketBuffer > 0 {
		if err := conn.SetReadBuffer(socketBuffer); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}

	if err := os.Chmod(path, unixSocketPerm); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return conn, nil
}

// CloseUnixSockets closes the sockets ListenOnUnixSockets bound and removes their directory.
func (lg *Group) CloseUnixSockets() error {
	lg.unixMu.Lock()
	defer lg.unixMu.Unlock()

	if lg.videoUnix == nil {
		return nil
	}

	err := errors.Join(lg.videoUnix.Close(), lg.audioUnix.Close(), os.RemoveAll(lg.unixDir))
	lg.unixDir, lg.videoUnix, lg.audioUnix = "", nil, nil

	return err
}

// readers return what the group reads: its unix sockets if bound, else its UDP ports; nil
// when neither is there.
func (lg *Group) videoReader() net.PacketConn {
	lg.unixMu.Lock()
	defer lg.unixMu.Unlock()

	if lg.videoUnix != nil {
		return lg.videoUnix
	}

	if lg.videoUDPReader != nil {
		return lg.videoUDPReader
	}

	return nil
}

func (lg *Group) audioReader() net.PacketConn {
	lg.unixMu.Lock()
	defer lg.unixMu.Unlock()

	if lg.audioUnix != nil {
		return lg.audioUnix
	}

	if lg.audioUDPReader != nil {
		return lg.audioUDPReader
	}

	return nil
}

// VideoPort returns the UDP port the video stream is read from.
func (lg *Group) VideoPort() int {
	return udpPort(lg.videoUDPReader)
}

// AudioPort returns the UDP port the audio stream is read from.
func (lg *Group) AudioPort() int {
	return udpPort(lg.audioUDPReader)
}

func udpPort(conn *net.UDPConn) int {
	if conn == nil {
		return 0
	}

	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return 0
	}

	return addr.Port
}

// ReservedTCPPort returns the reserved TCP port.
func (lg *Group) ReservedTCPPort() *net.TCPListener {
	return lg.reservedTCPPort
}

// VideoBufferSize returns the video buffer size.
func (lg *Group) VideoBufferSize() int {
	return lg.videoBufferSize
}

// AudioBufferSize returns the audio buffer size.
func (lg *Group) AudioBufferSize() int {
	return lg.audioBufferSize
}

// GetReadTimeout returns the currently configured read timeout.
// Returns 0 (NoTimeout) for blocking mode.
func (lg *Group) GetReadTimeout() time.Duration {
	return lg.readTimeout
}

// GetVideoMetrics returns video streaming metrics.
func (lg *Group) GetVideoMetrics() *StreamingMetrics {
	return &lg.videoMetrics
}

// GetAudioMetrics returns audio streaming metrics.
func (lg *Group) GetAudioMetrics() *StreamingMetrics {
	return &lg.audioMetrics
}

// getBufferFromPool gets a buffer from the pool, ensuring it has the required capacity.
func (lg *Group) getBufferFromPool(requiredSize int) []byte {
	buffer := bufferPool.Get().([]byte) //nolint:errcheck,forcetypeassert // the pool holds only []byte

	// Ensure buffer has enough capacity
	if cap(buffer) < requiredSize {
		// Return old buffer to pool and create new one
		bufferPool.Put(buffer) //nolint:staticcheck // SA6002: boxing the slice header is cheap next to a UDP read
		return make([]byte, requiredSize)
	}

	// Reset length but keep capacity
	return buffer[:requiredSize]
}

// returnBufferToPool returns buffer to the pool, but only if it's reasonably sized.
func (lg *Group) returnBufferToPool(buffer []byte) {
	const maxPoolBufferSize = 128 * 1024 // 128KB max to avoid memory bloat

	if cap(buffer) <= maxPoolBufferSize {
		// Reset to zero length but keep capacity
		buffer = buffer[:0]
		bufferPool.Put(buffer) //nolint:staticcheck // SA6002: boxing the slice header is cheap next to a UDP read
	}
	// If buffer is too large, let GC handle it
}

// ReadVideoData reads video data from UDP connection with context support.
func (lg *Group) ReadVideoData(ctx context.Context) ([]byte, error) {
	conn := lg.videoReader()
	if conn == nil {
		return nil, errors.New("video UDP reader is not initialized")
	}

	return lg.readUDPData(ctx, conn, lg.videoBufferSize, "video", &lg.videoMetrics)
}

// ReadAudioData reads audio data from UDP connection with context support.
// See ReadVideoData for detailed usage patterns and examples.
func (lg *Group) ReadAudioData(ctx context.Context) ([]byte, error) {
	conn := lg.audioReader()
	if conn == nil {
		return nil, errors.New("audio UDP reader is not initialized")
	}

	return lg.readUDPData(ctx, conn, lg.audioBufferSize, "audio", &lg.audioMetrics)
}

// readUDPData is an optimized implementation for reading UDP data with context support,
// buffer pooling, and performance metrics.
//
//nolint:cyclop // one read loop with its pooling and metrics
func (lg *Group) readUDPData(
	ctx context.Context,
	conn net.PacketConn,
	bufferSize int,
	dataType string,
	metrics *StreamingMetrics,
) ([]byte, error) {
	// Check if context is already canceled
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// Three modes of operation for streaming:
	if deadline, ok := ctx.Deadline(); ok {
		// Mode 1: Use context deadline (highest priority)
		_ = conn.SetReadDeadline(deadline)
	} else if lg.readTimeout > 0 {
		// Mode 2: Use configured timeout
		_ = conn.SetReadDeadline(time.Now().Add(lg.readTimeout))
	} else {
		// Mode 3: Blocking read (no timeout)
		// This is best for dedicated streaming goroutines that should wait for data
		_ = conn.SetReadDeadline(time.Time{})
	}

	// Get buffer from pool instead of allocating new one
	buffer := lg.getBufferFromPool(bufferSize)
	defer lg.returnBufferToPool(buffer)

	n, _, err := conn.ReadFrom(buffer)
	if err != nil {
		// Check context again in case it was canceled during read
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		// For streaming, timeout is normal when using timeouts - just return no data
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			metrics.PacketsDropped.Add(1)
			return nil, nil // No data available, not an error in streaming context
		}

		// Real network error - increment error counter
		metrics.ReadErrors.Add(1)

		return nil, fmt.Errorf("error reading %s data from UDP: %w", dataType, err)
	}

	if n == 0 {
		return nil, nil // No data received
	}

	// Update metrics
	metrics.PacketsRead.Add(1)
	metrics.BytesRead.Add(uint64(n)) //nolint:gosec // G115: n is a byte count, never negative
	metrics.LastReadTime.Store(time.Now().UnixNano())

	// Update moving average of packet size (simple exponential moving average)
	currentAvg := metrics.AvgPacketSize.Load()
	newAvg := (currentAvg*7 + uint64(n)) / 8 //nolint:gosec // G115: n is a byte count, never negative // EMA with alpha ≈ 0.125
	metrics.AvgPacketSize.Store(newAvg)

	// TODO: log a warning when n == bufferSize: the packet might be truncated, and the
	// buffer size might need increasing.

	// Create a copy of the data to return (so we can return buffer to pool)
	result := make([]byte, n)
	copy(result, buffer[:n])

	return result, nil
}

// ReadVideoDataBatch reads multiple video packets in a single call for high-throughput scenarios.
// This reduces system call overhead when processing high-frequency streams.
func (lg *Group) ReadVideoDataBatch(ctx context.Context, maxPackets int) ([][]byte, error) {
	conn := lg.videoReader()
	if conn == nil {
		return nil, errors.New("video UDP reader is not initialized")
	}

	return lg.readUDPDataBatch(ctx, conn, lg.videoBufferSize, maxPackets, &lg.videoMetrics)
}

// ReadAudioDataBatch reads multiple audio packets in a single call for high-throughput scenarios.
func (lg *Group) ReadAudioDataBatch(ctx context.Context, maxPackets int) ([][]byte, error) {
	conn := lg.audioReader()
	if conn == nil {
		return nil, errors.New("audio UDP reader is not initialized")
	}

	return lg.readUDPDataBatch(ctx, conn, lg.audioBufferSize, maxPackets, &lg.audioMetrics)
}

// readUDPDataBatch reads multiple UDP packets efficiently with minimal system calls.
func (lg *Group) readUDPDataBatch(
	ctx context.Context,
	conn net.PacketConn,
	bufferSize int,
	maxPackets int,
	metrics *StreamingMetrics,
) ([][]byte, error) {
	if maxPackets <= 0 {
		return nil, errors.New("maxPackets must be positive")
	}

	packets := make([][]byte, 0, maxPackets)

	// Set a short timeout for batch reading to avoid blocking too long
	if lg.readTimeout == NoTimeout {
		// For batch reading, use a short timeout even in blocking mode
		_ = conn.SetReadDeadline(time.Now().Add(ResponsiveTimeout))
	}

	for range maxPackets {
		// Check context before each read
		select {
		case <-ctx.Done():
			return packets, ctx.Err()
		default:
		}

		data, err := lg.readUDPData(ctx, conn, bufferSize, "batch", metrics)
		if err != nil {
			// If we got some packets, return them even if there was an error
			if len(packets) > 0 {
				return packets, nil
			}

			return nil, err
		}

		if data == nil {
			// No more data available, return what we have
			break
		}

		packets = append(packets, data)
	}

	return packets, nil
}

// StreamVideoData creates a channel that continuously streams video data.
// This is ideal for goroutine-based streaming scenarios.
func (lg *Group) StreamVideoData(ctx context.Context, bufferSize int) <-chan []byte {
	dataChan := make(chan []byte, bufferSize)

	go func() {
		defer close(dataChan)

		for {
			data, err := lg.ReadVideoData(ctx)
			if err != nil {
				if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
					return // Context canceled or the listener group was released
				}
				// Log error but continue streaming
				continue
			}

			if data != nil {
				select {
				case dataChan <- data:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return dataChan
}

// StreamAudioData creates a channel that continuously streams audio data.
func (lg *Group) StreamAudioData(ctx context.Context, bufferSize int) <-chan []byte {
	dataChan := make(chan []byte, bufferSize)

	go func() {
		defer close(dataChan)

		for {
			data, err := lg.ReadAudioData(ctx)
			if err != nil {
				if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
					return // Context canceled or the listener group was released
				}
				// Log error but continue streaming
				continue
			}

			if data != nil {
				select {
				case dataChan <- data:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return dataChan
}
