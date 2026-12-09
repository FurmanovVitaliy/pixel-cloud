package monitoring

import "time"

// SystemLoad is the system load.
type SystemLoad struct {
	CPU       float32
	RAM       float32
	GPU       float32
	NET       float32
	Custom    map[string]float32
	Timestamp time.Time
}
