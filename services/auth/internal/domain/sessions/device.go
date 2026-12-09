package sessions

import "regexp"

// The TV app (tv-app/) names itself in its WebView's user agent.
var tvApp = regexp.MustCompile(`PixelCloudTV/`)

var (
	browsers = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"Edge", regexp.MustCompile(`Edg/`)},
		{"Opera", regexp.MustCompile(`OPR/`)},
		{"Firefox", regexp.MustCompile(`Firefox/`)},
		{"Chrome", regexp.MustCompile(`Chrome/`)},
		{"Safari", regexp.MustCompile(`Safari/`)},
	}
	systems = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"Android", regexp.MustCompile(`Android`)},
		{"iOS", regexp.MustCompile(`iPhone|iPad|iPod`)},
		{"Windows", regexp.MustCompile(`Windows`)},
		{"macOS", regexp.MustCompile(`Mac OS X`)},
		{"ChromeOS", regexp.MustCompile(`CrOS`)},
		{"Linux", regexp.MustCompile(`Linux`)},
	}
)

// deviceName turns a user agent into words such as "Chrome on Linux". A session keeps only
// these words, not the user agent itself.
func deviceName(userAgent string) string {
	if tvApp.MatchString(userAgent) {
		return "PixelCloud TV app"
	}

	browser, system := "", ""

	for _, b := range browsers {
		if b.re.MatchString(userAgent) {
			browser = b.name
			break
		}
	}

	for _, s := range systems {
		if s.re.MatchString(userAgent) {
			system = s.name
			break
		}
	}

	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return system
	}

	return "Unknown device"
}
