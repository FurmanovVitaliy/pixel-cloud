package vaapi

import (
	"errors"
	"os"
	"path/filepath"
)

// PrimaryNodeFor returns the primary DRM node (/dev/dri/cardN) of the GPU that
// owns the given render node.
func PrimaryNodeFor(renderNode string) (string, error) {
	pattern := filepath.Join("/sys/class/drm", filepath.Base(renderNode), "device", "drm", "card*") //nolint:gocritic // filepathJoin: an absolute sysfs path

	matches, err := filepath.Glob(pattern)
	if err != nil {
		return "", err
	}

	if len(matches) == 0 {
		return "", errors.New("no primary node found for " + renderNode)
	}

	return filepath.Join("/dev/dri", filepath.Base(matches[0])), nil //nolint:gocritic // filepathJoin: an absolute device path
}

// Probe reports whether the render node is a GPU the session can encode on: the node is there
// and has a primary node.
func Probe(renderNode string) error {
	if _, err := os.Stat(renderNode); err != nil {
		return err
	}

	_, err := PrimaryNodeFor(renderNode)

	return err
}
