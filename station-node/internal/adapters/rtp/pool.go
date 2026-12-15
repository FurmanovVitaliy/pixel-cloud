package rtp

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
)

const (
	// minPacketBuffer is the Ethernet MTU: no RTP packet of a session is larger.
	minPacketBuffer    = 1500
	defaultReadTimeout = 100 * time.Millisecond
	// defaultBindHost keeps the session ports reachable from this machine only.
	defaultBindHost = "127.0.0.1"
)

// Pool hands out groups of three ports (video, audio, a reserved TCP port) from the range
// listeners.json gives.
type Pool struct {
	log       *slog.Logger
	config    Config
	usedPorts map[int]bool
	groups    map[*Group]GroupData
	mutex     sync.Mutex
}

// NewPool makes a pool; Load gives it its range.
func NewPool(log *slog.Logger) *Pool {
	return &Pool{
		log:       log.With(slog.String("component", "rtp")),
		usedPorts: make(map[int]bool),
		groups:    make(map[*Group]GroupData),
	}
}

// Load reads the pool's range from the listeners.json at paths[0].
func (p *Pool) Load(ctx context.Context, paths ...string) error {
	const op = "allocators.ListenerGroupAllocator.LoadConfiguration"

	log := p.log.With("op", op)

	config, ok := confkit.LoadOptionalJSON[Config](paths[0])
	if !ok {
		return ErrConfigNotFound.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			fieldPath:          paths[0],
		})
	}

	if config.MinUDPPortRange+3 >= config.MaxUDPPortRange {
		return ErrInvalidConfig.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			fieldPath:          paths[0],
			fieldError:         "min_udp_port_range must be less than max_udp_port_range + 3",
		})
	}

	if config.VideoReadBuffer < minPacketBuffer || config.AudioReadBuffer < minPacketBuffer {
		return ErrInvalidConfig.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			fieldPath:          paths[0],
			fieldError:         "video_read_buffer and audio_read_buffer must hold a whole RTP packet (at least 1500)",
		})
	}

	if config.SocketBuffer < config.VideoReadBuffer {
		return ErrInvalidConfig.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			fieldPath:          paths[0],
			fieldError:         "udp_socket_buffer must not be smaller than one packet",
		})
	}

	if config.BindHost == "" {
		config.BindHost = defaultBindHost
	}

	if net.ParseIP(config.BindHost) == nil {
		return ErrInvalidConfig.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			fieldPath:          paths[0],
			fieldError:         "bind_host must be an IP address",
		})
	}

	// A blocking read cannot be interrupted when the stream is canceled.
	if config.ReadTimeout <= 0 {
		config.ReadTimeout = defaultReadTimeout
	}

	p.config = config

	log.InfoContext(ctx, msgAllocatorInitialized,
		slog.String(fieldAllocatorType, "rtp"),
		slog.Int("min_port", config.MinUDPPortRange),
		slog.Int("max_port", config.MaxUDPPortRange),
	)

	return nil
}

// Take hands out a group of free ports.
func (p *Pool) Take(ctx context.Context) (*Group, error) {
	const op = "rtp.Pool.Take"

	log := p.log.With("op", op)

	listenerData, err := p.getPortTriple()
	if err != nil {
		return nil, err
	}

	err = listenerData.VideoUDPConn.SetReadBuffer(p.config.SocketBuffer)
	if err != nil {
		return nil, apperror.Wrap(err, ErrAllocationFailed.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			"operation":        "set_video_socket_buffer",
			"buffer_size":      strconv.Itoa(p.config.SocketBuffer),
		}))
	}

	err = listenerData.AudioUDPConn.SetReadBuffer(p.config.SocketBuffer)
	if err != nil {
		return nil, apperror.Wrap(err, ErrAllocationFailed.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			"operation":        "set_audio_socket_buffer",
			"buffer_size":      strconv.Itoa(p.config.SocketBuffer),
		}))
	}

	// Safe type assertions for generating resource ID
	videoAddr, ok := listenerData.VideoUDPConn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return nil, ErrInvalidAddressType.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			"address_type":     "video_udp",
			fieldExpectedType:  "*net.UDPAddr",
		})
	}

	audioAddr, ok := listenerData.AudioUDPConn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return nil, ErrInvalidAddressType.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			"address_type":     "audio_udp",
			fieldExpectedType:  "*net.UDPAddr",
		})
	}

	tcpAddr, ok := listenerData.ReservedTCPPort.Addr().(*net.TCPAddr)
	if !ok {
		return nil, ErrInvalidAddressType.WithFields(apperror.ErrorFields{
			fieldAllocatorType: poolName,
			"address_type":     "tcp",
			fieldExpectedType:  "*net.TCPAddr",
		})
	}

	group := NewGroup(listenerData)

	p.mutex.Lock()
	p.groups[group] = listenerData
	p.mutex.Unlock()

	log.DebugContext(ctx, msgResourceAllocated,
		slog.String("video_port", videoAddr.String()),
		slog.String("audio_port", audioAddr.String()),
		slog.String("tcp_port", tcpAddr.String()),
	)

	return group, nil
}

// Give closes the group's sockets and frees its ports.
func (p *Pool) Give(ctx context.Context, group *Group) error {
	const op = "rtp.Pool.Give"

	log := p.log.With("op", op)

	p.mutex.Lock()

	listenerData, ok := p.groups[group]
	if !ok {
		p.mutex.Unlock()

		return ErrResourceNotFound.WithFields(apperror.ErrorFields{fieldAllocatorType: poolName})
	}

	// Extract port addresses safely
	portAddresses := p.extractPortAddresses(ctx, listenerData)

	// Close all connections and free ports
	p.closeConnectionsAndFreePorts(ctx, listenerData, portAddresses)

	if err := group.CloseUnixSockets(); err != nil {
		log.WarnContext(ctx, "failed to close the unix sockets of the listener group", slog.Any("error", err))
	}

	delete(p.groups, group)
	p.mutex.Unlock()

	log.DebugContext(ctx, msgResourceReleased,
		slog.Int("video_port", group.VideoPort()),
		slog.Int("audio_port", group.AudioPort()),
	)

	return nil
}

// GetAvailableCount returns the number of available listener groups.
func (p *Pool) GetAvailableCount() int {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// Calculate approximately how many triples of ports are available
	totalPorts := p.config.MaxUDPPortRange - p.config.MinUDPPortRange + 1
	usedCount := len(p.usedPorts)
	availablePorts := totalPorts - usedCount

	// Conservative estimate: divide by 3 as we need consecutive port triples
	return availablePorts / 3
}

// GetTotalCount returns the total number of listener groups.
func (p *Pool) GetTotalCount() int {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// Calculate maximum possible listener groups based on available port range
	totalPorts := p.config.MaxUDPPortRange - p.config.MinUDPPortRange + 1
	if totalPorts < 3 {
		return 0
	}

	return (totalPorts - 2) / 3
}

// portAddresses holds safely extracted port addresses.
type portAddresses struct {
	videoAddr *net.UDPAddr
	audioAddr *net.UDPAddr
	tcpAddr   *net.TCPAddr
}

// extractPortAddresses safely extracts port addresses from listener data.
func (p *Pool) extractPortAddresses(
	ctx context.Context,
	listenerData GroupData,
) portAddresses {
	const op = "allocators.ListenerGroupAllocator.extractPortAddresses"

	log := p.log.With("op", op)

	var addrs portAddresses

	if videoAddr, ok := listenerData.VideoUDPConn.LocalAddr().(*net.UDPAddr); ok {
		addrs.videoAddr = videoAddr
	} else {
		log.WarnContext(ctx, "invalid video UDP address type")
	}

	if audioAddr, ok := listenerData.AudioUDPConn.LocalAddr().(*net.UDPAddr); ok {
		addrs.audioAddr = audioAddr
	} else {
		log.WarnContext(ctx, "invalid audio UDP address type")
	}

	if tcpAddr, ok := listenerData.ReservedTCPPort.Addr().(*net.TCPAddr); ok {
		addrs.tcpAddr = tcpAddr
	} else {
		log.WarnContext(ctx, "invalid TCP address type")
	}

	return addrs
}

// closeConnectionsAndFreePorts closes all connections and frees the associated ports.
func (p *Pool) closeConnectionsAndFreePorts(
	ctx context.Context,
	listenerData GroupData,
	addrs portAddresses,
) {
	const op = "allocators.ListenerGroupAllocator.closeConnectionsAndFreePorts"

	log := p.log.With("op", op)

	// Close video UDP connection
	if err := listenerData.VideoUDPConn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.WarnContext(ctx, "failed to close video udp conn", slog.Any("error", err))
	} else if addrs.videoAddr != nil {
		delete(p.usedPorts, addrs.videoAddr.Port)
	}

	// Close audio UDP connection
	if err := listenerData.AudioUDPConn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.WarnContext(ctx, "failed to close audio udp conn", slog.Any("error", err))
	} else if addrs.audioAddr != nil {
		delete(p.usedPorts, addrs.audioAddr.Port)
	}

	// Close TCP connection
	if err := listenerData.ReservedTCPPort.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		log.WarnContext(ctx, "failed to close reserved tcp port", slog.Any("error", err))
	} else if addrs.tcpAddr != nil {
		delete(p.usedPorts, addrs.tcpAddr.Port)
	}
}

// getPortTriple finds and allocates three consecutive ports for a listener group.
func (p *Pool) getPortTriple() (GroupData, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	for port := p.config.MinUDPPortRange; port <= p.config.MaxUDPPortRange-2; port++ {
		if p.usedPorts[port] || p.usedPorts[port+1] || p.usedPorts[port+2] {
			continue
		}

		udpAddr1, _ := net.ResolveUDPAddr("udp", net.JoinHostPort(p.config.BindHost, strconv.Itoa(port)))

		udp1, err := net.ListenUDP("udp", udpAddr1)
		if err != nil {
			continue
		}

		udpAddr2, _ := net.ResolveUDPAddr("udp", net.JoinHostPort(p.config.BindHost, strconv.Itoa(port+1)))

		udp2, err := net.ListenUDP("udp", udpAddr2)
		if err != nil {
			_ = udp1.Close()
			continue
		}

		tcpAddr, _ := net.ResolveTCPAddr("tcp", net.JoinHostPort(p.config.BindHost, strconv.Itoa(port+2)))

		tcp, err := net.ListenTCP("tcp", tcpAddr)
		if err != nil {
			_ = udp1.Close()
			_ = udp2.Close()

			continue
		}

		p.usedPorts[port] = true
		p.usedPorts[port+1] = true
		p.usedPorts[port+2] = true

		return GroupData{
			VideoUDPConn:    udp1,
			AudioUDPConn:    udp2,
			ReservedTCPPort: tcp,
			VideoBufferSize: p.config.VideoReadBuffer,
			AudioBufferSize: p.config.AudioReadBuffer,
			ReadTimeout:     p.config.ReadTimeout,
			SocketBuffer:    p.config.SocketBuffer,
		}, nil
	}

	return GroupData{}, ErrResourceLimit.WithFields(apperror.ErrorFields{
		fieldAllocatorType: poolName,
	})
}
