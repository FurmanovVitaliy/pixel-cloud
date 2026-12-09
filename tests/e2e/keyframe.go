package e2e

// H.264 NAL unit types of RFC 6184 that matter here.
const (
	nalIDR  = 5
	nalSTAP = 24
	nalFUA  = 28
)

// h264KeyFrame says whether an RTP payload of H.264 starts or carries an IDR picture: a single
// IDR unit, an aggregate (STAP-A) holding one, or the first fragment (FU-A) of one.
func h264KeyFrame(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}

	switch payload[0] & 0x1f {
	case nalIDR:
		return true
	case nalSTAP:
		for rest := payload[1:]; len(rest) > 2; {
			size := int(rest[0])<<8 | int(rest[1])
			if size == 0 || len(rest) < 2+size {
				return false
			}

			if rest[2]&0x1f == nalIDR {
				return true
			}

			rest = rest[2+size:]
		}
	case nalFUA:
		return len(payload) > 1 && payload[1]&0x80 != 0 && payload[1]&0x1f == nalIDR
	}

	return false
}
