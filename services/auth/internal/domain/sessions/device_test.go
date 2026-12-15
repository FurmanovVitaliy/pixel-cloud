package sessions

import "testing"

func TestDeviceName(t *testing.T) {
	t.Parallel()

	for ua, want := range map[string]string{
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36":                                                                   "Chrome on Linux",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36 Edg/130.0":                                               "Edge on Windows",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1":                             "Safari on iOS",
		"Mozilla/5.0 (Android 15; Mobile; rv:132.0) Gecko/132.0 Firefox/132.0":                                                                                                "Firefox on Android",
		"Mozilla/5.0 (Linux; Android 11; 2020/2021 UHD Android TV; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/157.0 Mobile Safari/537.36 PixelCloudTV/0.3": "PixelCloud TV app",
		"Mozilla/5.0 (compatible) Firefox/132.0": "Firefox",
		"Mozilla/5.0 (X11; Linux x86_64)":        "Linux",
		"grpc-go/1.70":                           "Unknown device",
		"":                                       "Unknown device",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("deviceName(%q) = %q, want %q", ua, got, want)
		}
	}
}
