package monitoring

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Config is the config.
type Config struct {
	CollectionInterval time.Duration
	NetworkInterface   string
	GPUType            string
	HistorySize        int
	EnableCPU          bool
	EnableRAM          bool
	EnableGPU          bool
	EnableNET          bool
}

// MetricCollector is the metric collector.
type MetricCollector interface {
	Collect(ctx context.Context) (float32, error)
	Name() string
	IsEnabled() bool
}

// Service measures the station's load at an interval and keeps its recent history.
type Service struct {
	log    *slog.Logger
	config *Config

	collectors map[string]MetricCollector

	// State
	history     []SystemLoad
	currentLoad SystemLoad

	// Control
	mu       sync.RWMutex
	wg       sync.WaitGroup
	ticker   *time.Ticker
	running  bool
	stopChan chan struct{}
}

// New makes the monitoring service of the config; Start begins the measuring.
func New(log *slog.Logger, config *Config) *Service {
	return &Service{
		log:        log.With(slog.String("component", "monitoring")),
		config:     config,
		history:    make([]SystemLoad, 0, config.HistorySize),
		collectors: make(map[string]MetricCollector),
	}
}

// Start measures the load now and then at the config's interval until Stop or ctx ends.
func (m *Service) Start(ctx context.Context) error {
	op := "monitoring.service.Start"
	log := m.log.With(slog.String("op", op))

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return ErrServiceAlreadyRunning
	}

	m.ticker = time.NewTicker(m.config.CollectionInterval)
	m.stopChan = make(chan struct{})
	m.running = true

	m.initializeCollectors()

	m.wg.Go(func() {
		m.monitorLoop(ctx)
	})

	log.InfoContext(ctx, "monitoring service started",
		slog.Duration("interval", m.config.CollectionInterval),
	)

	return nil
}

// AddCustomCollector adds a metric of the station's own, such as its free player slots.
func (m *Service) AddCustomCollector(name string, function func() (float32, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()

	customCollector := NewCustomCollector(name, function)
	m.collectors[customCollector.Name()] = customCollector
}

// Stop ends the measuring.
func (m *Service) Stop() error {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return nil
	}

	m.running = false

	// Signal shutdown to goroutine
	if m.stopChan != nil {
		close(m.stopChan)
	}

	// Stop ticker
	if m.ticker != nil {
		m.ticker.Stop()
	}
	m.mu.Unlock()

	// Wait for goroutine to finish (without holding lock)
	m.wg.Wait()

	return nil
}

func (m *Service) initializeCollectors() {
	if m.config.EnableCPU {
		m.collectors["cpu"] = NewCPUCollector(m.config.EnableCPU)
	}

	if m.config.EnableRAM {
		m.collectors["ram"] = NewRAMCollector(m.config.EnableRAM)
	}

	if m.config.EnableNET {
		m.collectors["net"] = NewNETCollector(m.config.EnableNET, m.config.NetworkInterface)
	}

	if m.config.EnableGPU {
		m.collectors["gpu"] = NewGPUCollector(m.config.EnableGPU, m.config.GPUType)
	}
}

func (m *Service) monitorLoop(ctx context.Context) {
	for {
		select {
		case <-m.ticker.C:
			m.collectMetrics(ctx)
		case <-m.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}

func (m *Service) collectMetrics(ctx context.Context) {
	op := "monitoring.service.collectMetrics"
	log := m.log.With(slog.String("op", op))

	load := SystemLoad{
		Timestamp: time.Now(),
		Custom:    make(map[string]float32),
	}

	for name, collector := range m.collectors {
		if collector.IsEnabled() {
			if value, err := collector.Collect(ctx); err == nil {
				switch name {
				case "cpu":
					load.CPU = value
				case "ram":
					load.RAM = value
				case "net":
					load.NET = value
				case "gpu":
					load.GPU = value
				default:
					load.Custom[name] = value
				}
			} else {
				log.WarnContext(ctx, "failed to collect metric from collector", slog.String("collector", name), slog.Any("error", err))
				continue
			}
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.currentLoad = load

	m.history = append(m.history, load)
	if len(m.history) > m.config.HistorySize {
		m.history = m.history[1:]
	}
}

// GetCurrentLoad is the last measure.
func (m *Service) GetCurrentLoad() SystemLoad {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.currentLoad
}

// GetAverageLoad is the average of the measures in the history.
func (m *Service) GetAverageLoad() SystemLoad {
	m.mu.RLock()
	defer m.mu.RUnlock()

	averageLoad := SystemLoad{
		Timestamp: time.Now(),
		Custom:    make(map[string]float32),
	}

	if len(m.history) == 0 {
		return averageLoad
	}

	historyLen := float32(len(m.history))
	for _, load := range m.history {
		averageLoad.CPU += load.CPU / historyLen
		averageLoad.RAM += load.RAM / historyLen
		averageLoad.NET += load.NET / historyLen

		averageLoad.GPU += load.GPU / historyLen
		for name, value := range load.Custom {
			averageLoad.Custom[name] += value / historyLen
		}
	}

	return averageLoad
}

// Reset forgets the history.
func (m *Service) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.history = make([]SystemLoad, 0, m.config.HistorySize)
	m.currentLoad = SystemLoad{
		Timestamp: time.Now(),
		Custom:    make(map[string]float32),
	}
}

// ResetAndRecalculate forgets the history and measures anew.
func (m *Service) ResetAndRecalculate(ctx context.Context) {
	m.Reset()
	m.collectMetrics(ctx)
}
