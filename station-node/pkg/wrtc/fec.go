package wrtc

import (
	"fmt"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/flexfec"
	"github.com/pion/webrtc/v4"
)

// fecPayloadType is the payload type of the FlexFEC-03 repair packets.
const fecPayloadType = 118

// FEC is how much FlexFEC-03 the station sends beside the video: Repair repair packets for
// every Media video packets. The browser rebuilds a lost packet from them without asking for
// it again. Zero is none.
type FEC struct {
	Media  uint32
	Repair uint32
}

func (f FEC) on() bool { return f.Media > 0 && f.Repair > 0 }

// configureFEC offers FlexFEC-03 when asked; it goes before the NACK and TWCC interceptors, as
// pion asks.
func configureFEC(fec FEC, media *webrtc.MediaEngine, interceptors *interceptor.Registry) error {
	if !fec.on() {
		return nil
	}

	if err := webrtc.ConfigureFlexFEC03(fecPayloadType, media, interceptors,
		flexfec.NumMediaPackets(fec.Media), flexfec.NumFECPackets(fec.Repair)); err != nil {
		return fmt.Errorf("configure FlexFEC: %w", err)
	}

	return nil
}

// fecTaken tells whether the answer took FlexFEC-03: only then does the browser get it.
func (p *Peer) fecTaken() bool {
	return takes(p.videoSender.GetParameters().Codecs, webrtc.MimeTypeFlexFEC03)
}
