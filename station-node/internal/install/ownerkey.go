package install

import (
	"crypto/ed25519"
	"errors"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
)

// ownerKey is the owner's public signing key, base64, set when the owner builds the station
// binary: go build -ldflags "-X .../internal/install.ownerKey=<owner.pub>". A station takes
// only an update this key signed.
var ownerKey string

// builtInOwnerKey is the owner key this binary was built with.
func builtInOwnerKey() (ed25519.PublicKey, error) {
	if ownerKey == "" {
		return nil, errors.New("this binary carries no owner key: install with the binary the owner built")
	}

	return trust.ParsePublicKey(ownerKey)
}
