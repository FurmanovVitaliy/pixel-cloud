package monitoring

import "context"

// CustomCollector is the custom collector.
type CustomCollector struct {
	name     string
	function func() (float32, error)
}

// NewCustomCollector creates a custom collector.
func NewCustomCollector(name string, function func() (float32, error)) *CustomCollector {
	return &CustomCollector{
		name:     name,
		function: function,
	}
}

// Collect returns the value of the collector's function.
func (c *CustomCollector) Collect(ctx context.Context) (float32, error) {
	return c.function()
}

// Name returns the collector's name.
func (c *CustomCollector) Name() string {
	return c.name
}

// IsEnabled reports whether the collector is enabled.
func (c *CustomCollector) IsEnabled() bool {
	return true
}
