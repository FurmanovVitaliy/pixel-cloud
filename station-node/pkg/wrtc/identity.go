package wrtc

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/pion/webrtc/v4"
)

// identityChannelLabel is the data channel of the station's handshake: the player's
// browser sends a nonce, the station answers with its identity key's signature.
const identityChannelLabel = "identity"

// handshakeNonceSize is the size of the browser's nonce.
const handshakeNonceSize = 32

// HandshakeMessage is what the station signs in the handshake: the browser's nonce and the
// fingerprints of both ends of this very DTLS connection, so a signature made for one
// connection does not vouch for another. The browser builds the same text.
func HandshakeMessage(nonce, stationFingerprint, playerFingerprint string) []byte {
	return []byte("pixel-cloud station handshake v1\n" + nonce + "\n" + stationFingerprint + "\n" + playerFingerprint)
}

// SDPFingerprint returns the first a=fingerprint of an SDP as "sha-256 AB:CD:...", the form
// Fingerprint gives; empty when there is none.
func SDPFingerprint(sdp string) string {
	for line := range strings.Lines(sdp) {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "a=fingerprint:")
		if !ok {
			continue
		}

		algorithm, digest, _ := strings.Cut(value, " ")

		return strings.ToLower(algorithm) + " " + strings.ToUpper(digest)
	}

	return ""
}

type challenge struct {
	Nonce string `json:"nonce"`
}

type signedChallenge struct {
	Signature string `json:"signature"`
}

// openIdentityChannel offers the handshake channel; the station answers each nonce on it.
func (p *Peer) openIdentityChannel(key ed25519.PrivateKey) error {
	channel, err := p.conn.CreateDataChannel(identityChannelLabel, nil)
	if err != nil {
		return err
	}

	channel.OnMessage(func(msg webrtc.DataChannelMessage) {
		reply, err := p.signChallenge(key, msg.Data)
		if err != nil {
			p.log.Warn("identity handshake refused", "error", err)
			return
		}

		if err := channel.SendText(string(reply)); err != nil {
			p.log.Warn("identity handshake not sent", "error", err)
		}
	})

	return nil
}

func (p *Peer) signChallenge(key ed25519.PrivateKey, data []byte) ([]byte, error) {
	var c challenge
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}

	if raw, err := base64.StdEncoding.DecodeString(c.Nonce); err != nil || len(raw) != handshakeNonceSize {
		return nil, errors.New("the nonce is not 32 bytes of base64")
	}

	local, remote := p.conn.LocalDescription(), p.conn.RemoteDescription()
	if local == nil || remote == nil {
		return nil, errors.New("the connection has no descriptions yet")
	}

	message := HandshakeMessage(c.Nonce, SDPFingerprint(local.SDP), SDPFingerprint(remote.SDP))

	return json.Marshal(signedChallenge{Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, message))})
}
