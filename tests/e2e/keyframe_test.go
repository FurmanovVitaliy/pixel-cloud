package e2e

import "testing"

func TestH264KeyFrame(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		payload []byte
		want    bool
	}{
		{"empty", nil, false},
		{"single IDR", []byte{0x65, 0x88}, true},
		{"single non-IDR slice", []byte{0x41, 0x9a}, false},
		{"STAP-A with SPS, PPS and IDR", []byte{0x78, 0, 2, 0x67, 0x42, 0, 1, 0x68, 0, 2, 0x65, 0x88}, true},
		{"STAP-A with SPS and PPS only", []byte{0x78, 0, 2, 0x67, 0x42, 0, 1, 0x68}, false},
		{"STAP-A cut short", []byte{0x78, 0, 9, 0x65}, false},
		{"FU-A start of IDR", []byte{0x7c, 0x85, 0x88}, true},
		{"FU-A middle of IDR", []byte{0x7c, 0x05, 0x88}, false},
		{"FU-A start of non-IDR", []byte{0x7c, 0x81, 0x9a}, false},
	}

	for _, c := range cases {
		if got := h264KeyFrame(c.payload); got != c.want {
			t.Errorf("%s: h264KeyFrame = %v, want %v", c.name, got, c.want)
		}
	}
}
