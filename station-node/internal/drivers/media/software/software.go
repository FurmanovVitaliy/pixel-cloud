package software

// PrimaryNodeFor reports no DRM primary node: software sessions encode on the CPU without
// passing a GPU device into the container.
func PrimaryNodeFor(_ string) (string, error) {
	return "", nil
}

// Probe always succeeds because software encoding needs no DRM render node on the host.
func Probe(_ string) error {
	return nil
}
