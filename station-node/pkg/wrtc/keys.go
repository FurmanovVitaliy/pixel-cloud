package wrtc

import "github.com/pion/webrtc/v4"

// keysChannelLabel is the data channel the player's browser gives the station the keys of the
// player's data on, once it has checked the station on the identity channel.
const keysChannelLabel = "keys"

// maxKeysMessage bounds a message on the keys channel: two data keys with their versions, and the
// player's Steam sign-in for a station the owner trusts, some 30 KiB of it.
const maxKeysMessage = 64 << 10

// openKeysChannel offers the keys channel; what comes on it goes to the handlers.
func (p *Peer) openKeysChannel() error {
	channel, err := p.conn.CreateDataChannel(keysChannelLabel, nil)
	if err != nil {
		return err
	}

	channel.OnOpen(func() {
		if p.handlers.OnKeysOpen != nil {
			p.handlers.OnKeysOpen(func(data []byte) error { return channel.SendText(string(data)) })
		}
	})

	channel.OnMessage(func(msg webrtc.DataChannelMessage) {
		if len(msg.Data) == 0 || len(msg.Data) > maxKeysMessage || p.handlers.OnKeys == nil {
			return
		}

		p.handlers.OnKeys(msg.Data)
	})

	return nil
}
