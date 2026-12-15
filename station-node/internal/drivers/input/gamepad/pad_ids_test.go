package gamepad

import "testing"

func TestPadIDs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		vendor, product string
		v, p            uint16
	}{
		{"2dc8", "3106", 0x2dc8, 0x3106}, // 8BitDo Ultimate keeps its ids
		{"045e", "0b12", 0x045e, 0x0b12},
		{"054c", "09cc", 0x045e, 0x028e}, // a DualShock 4 is not of the Xbox layout
		{"", "", 0x045e, 0x028e},
		{"2dc8", "31060", 0x045e, 0x028e},
		{"zz", "3106", 0x045e, 0x028e},
	}
	for _, c := range cases {
		if v, p := PadIDs(c.vendor, c.product); v != c.v || p != c.p {
			t.Errorf("PadIDs(%q, %q) = %04x:%04x, want %04x:%04x", c.vendor, c.product, v, p, c.v, c.p)
		}
	}
}
