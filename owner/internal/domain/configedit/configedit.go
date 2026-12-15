// Package configedit masks secrets in VPS configuration files and validates edits before write.
//
// Boundaries: pure text masking, unmasking, space checks, and YAML validation; SSH I/O lives in adapters/vps.
// Invariants: secret values are replaced by ‹hidden:N› marks on read and restored only for matching SHA-256 sums.
// Errors: ErrConfigChanged on version mismatch, or descriptive validation errors on invalid marks, spaces, or YAML.
// Concurrency: stateless and safe for concurrent use.
package configedit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Format is how a configuration's lines name their values.
type Format int

// Supported configuration file line formats.
const (
	FormatYAML  Format = iota // key: value
	FormatSpace               // key value
	FormatEqual               // key=value
)

// ConfigFile is a service's configuration on the VPS.
type ConfigFile struct {
	Path   string
	Format Format
}

// MaxSize bounds configuration files read from or written to the VPS.
const MaxSize = 256 << 10

// Backups is how many panel backup copies of a configuration stay beside it.
const Backups = 5

var files = map[string]ConfigFile{
	"auth":       {"/srv/pixel-cloud/config/auth.yaml", FormatYAML},
	"hub":        {"/srv/pixel-cloud/config/hub.yaml", FormatYAML},
	"gateway":    {"/srv/pixel-cloud/config/gateway.yaml", FormatYAML},
	"redis-auth": {"/srv/pixel-cloud/config/redis-auth.conf", FormatSpace},
	"redis-hub":  {"/srv/pixel-cloud/config/redis-hub.conf", FormatSpace},
	"coturn":     {"/srv/pixel-cloud/config/turnserver.conf", FormatEqual},
	"caddy":      {"/opt/pixel-cloud/Caddyfile", FormatSpace},
}

// File returns the ConfigFile metadata for service, if editable by the panel.
func File(service string) (ConfigFile, bool) {
	f, ok := files[service]
	return f, ok
}

// Services returns all service names whose configurations are editable.
func Services() []string {
	out := make([]string, 0, len(files))
	for k := range files {
		out = append(out, k)
	}

	return out
}

// Lang returns the syntax highlighting language name for f.
func (f ConfigFile) Lang() string {
	switch {
	case f.Format == FormatYAML:
		return "yaml"
	case strings.HasSuffix(f.Path, "Caddyfile"):
		return "caddy"
	default:
		return "conf"
	}
}

// Config is a configuration as the panel shows it: every secret is a mark.
type Config struct {
	Service string
	Path    string
	Text    string
	// Sum is the sha256 of the file as read: a write over another version is refused.
	Sum    string
	Hidden int
	// Lang is the syntax the editor highlights: yaml, caddy or conf.
	Lang string
}

// ErrConfigChanged tells the file on the VPS is not the one the owner edited.
var ErrConfigChanged = errors.New("the file changed on the VPS since it was opened: open it again")

// Written is what a save of a configuration did.
type Written struct {
	Changed bool
	// NewMode is the hub's library mode when a save of hub.yaml changed it, empty otherwise:
	// the stations then need the session image of that mode.
	NewMode string
}

var (
	secretKey = regexp.MustCompile(`(?i)(secret|passw|^pass$|token|(^|[_.-])key$|requirepass|masterauth|hmac|credential|api[_-]?key)`)
	notSecret = regexp.MustCompile(`(?i)([_.-](ttl|timeout|expires?|lifetime|file|path|dir|url))$`)
	yamlLine  = regexp.MustCompile(`^(\s*(?:-\s+)?)([A-Za-z0-9_.-]+)(\s*:[ \t]+)(.*)$`)
	spaceLine = regexp.MustCompile(`^(\s*)([A-Za-z0-9_.-]+)([ \t]+)(.*)$`)
	equalLine = regexp.MustCompile(`^(\s*)([A-Za-z0-9_.-]+)(\s*=\s*)(.*)$`)
	hiddenRe  = regexp.MustCompile(`‹hidden:(\d+)›`)
)

func hiddenMark(n int) string { return "‹hidden:" + strconv.Itoa(n) + "›" }

// SHA256Hex returns the lowercase hex SHA-256 digest of text.
func SHA256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Present masks secrets in raw text and builds a Config view for service.
func Present(service string, file ConfigFile, raw string) Config {
	shown, hidden := Mask(raw, file.Format)

	return Config{
		Service: service,
		Path:    file.Path,
		Text:    shown,
		Sum:     SHA256Hex(raw),
		Hidden:  len(hidden),
		Lang:    file.Lang(),
	}
}

// PrepareEdit validates edited against the current raw file text and sum, returning the
// unmasked next text, whether anything changed, and any new hub mode.
func PrepareEdit(service string, file ConfigFile, raw, sum, edited string) (next string, written Written, err error) {
	if SHA256Hex(raw) != sum {
		return "", Written{}, ErrConfigChanged
	}

	_, hidden := Mask(raw, file.Format)

	next, err = Unmask(strings.ReplaceAll(edited, "\r\n", "\n"), hidden)
	if err != nil {
		return "", Written{}, err
	}

	if spaceErr := CheckSpaces(raw, next); spaceErr != nil {
		return "", Written{}, spaceErr
	}

	if file.Format == FormatYAML {
		var doc any
		if yamlErr := yaml.Unmarshal([]byte(next), &doc); yamlErr != nil {
			return "", Written{}, fmt.Errorf("not YAML, nothing written: %w", yamlErr)
		}
	}

	if next == raw {
		return next, Written{}, nil
	}

	written = Written{Changed: true}
	if was, now := HubMode(raw), HubMode(next); service == "hub" && was != now {
		written.NewMode = now
	}

	return next, written, nil
}

// Mask hides secret values in text and returns the masked text and hidden values in mark order.
func Mask(text string, format Format) (string, []string) {
	line := map[Format]*regexp.Regexp{FormatYAML: yamlLine, FormatSpace: spaceLine, FormatEqual: equalLine}[format]

	lines := strings.Split(text, "\n")

	var hidden []string

	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}

		m := line.FindStringSubmatch(l)
		if len(m) < 5 || !secretKey.MatchString(m[2]) || notSecret.MatchString(m[2]) {
			continue
		}

		open, value, rest := splitValue(m[4], format)
		if value == "" || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "${") {
			continue
		}

		hidden = append(hidden, value)
		lines[i] = m[1] + m[2] + m[3] + open + hiddenMark(len(hidden)) + rest
	}

	return strings.Join(lines, "\n"), hidden
}

// Unmask restores hidden values for their ‹hidden:N› marks.
func Unmask(text string, hidden []string) (string, error) {
	var bad error

	out := hiddenRe.ReplaceAllStringFunc(text, func(mark string) string {
		n, _ := strconv.Atoi(hiddenRe.FindStringSubmatch(mark)[1])
		if n < 1 || n > len(hidden) {
			bad = fmt.Errorf("%s is not a hidden value of this file: type the value whole", mark)
			return mark
		}

		return hidden[n-1]
	})

	return out, bad
}

func splitValue(rest string, format Format) (open, value, closing string) {
	if rest == "" {
		return "", "", ""
	}

	if q := rest[0]; q == '\'' || q == '"' {
		if end := closingQuote(rest[1:], q, format); end >= 0 {
			return rest[:1], rest[1 : end+1], rest[end+1:]
		}
	}

	if format == FormatYAML {
		if before, _, found := strings.Cut(rest, " #"); found {
			value := strings.TrimRight(before, " \t")
			return "", value, rest[len(value):]
		}
	}

	trimmed := strings.TrimRight(rest, " \t")

	return "", trimmed, rest[len(trimmed):]
}

func closingQuote(s string, q byte, format Format) int {
	for i := 0; i < len(s); i++ {
		if q == '\'' && format == FormatYAML {
			if s[i] != '\'' {
				continue
			}

			if i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}

			return i
		}

		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}

		if s[i] == q {
			return i
		}
	}

	return -1
}

const maxSpaceLines = 5

// CheckSpaces rejects edits whose new or changed lines end in whitespace or contain invisible spaces.
func CheckSpaces(was, next string) error {
	old := map[string]bool{}
	for line := range strings.SplitSeq(was, "\n") {
		old[line] = true
	}

	var bad []string

	for i, line := range strings.Split(next, "\n") {
		if old[line] {
			continue
		}

		switch {
		case strings.TrimRight(line, " \t") != line:
			bad = append(bad, fmt.Sprintf("line %d ends in a space", i+1))
		case strings.ContainsAny(line, "\u00a0\u2007\u202f\u200b\u200c\u200d\u2060\ufeff"):
			bad = append(bad, fmt.Sprintf("line %d has a no-break or invisible space", i+1))
		}
	}

	if len(bad) == 0 {
		return nil
	}

	if len(bad) > maxSpaceLines {
		bad = append(bad[:maxSpaceLines], fmt.Sprintf("%d more", len(bad)-maxSpaceLines))
	}

	return fmt.Errorf("stray spaces, nothing written: %s", strings.Join(bad, "; "))
}

// HubMode returns the library mode named in hub.yaml, defaulting to "circle".
func HubMode(text string) string {
	var cfg struct {
		Mode string `yaml:"mode"`
	}

	if err := yaml.Unmarshal([]byte(text), &cfg); err != nil || cfg.Mode == "" {
		return "circle"
	}

	return cfg.Mode
}

// WriteInPlaceCommand returns the shell script that atomically verifies, backs up, and overwrites path.
func WriteInPlaceCommand(path, was, next string) string {
	return "umask 077; f='" + path + "'\n" +
		"printf '%s  %s\\n' " + was + " \"$f\" | sha256sum -c >/dev/null 2>&1 || { echo \"$f changed on the VPS since it was read: open it again\" >&2; exit 3; }\n" +
		"cat > \"$f.new\" || exit 4\n" +
		"printf '%s  %s\\n' " + next + " \"$f.new\" | sha256sum -c >/dev/null 2>&1 || { rm -f \"$f.new\"; echo \"$f did not arrive whole: nothing changed\" >&2; exit 4; }\n" +
		"cp -p \"$f\" \"$f.bak-panel-$(date -u +%Y%m%dT%H%M%SZ)\" || { rm -f \"$f.new\"; exit 5; }\n" +
		"cat \"$f.new\" > \"$f\" || exit 6\n" +
		"rm -f \"$f.new\"\n" +
		"ls -1t \"$f\".bak-panel-* | tail -n +" + strconv.Itoa(Backups+1) + " | xargs -r rm -f"
}
