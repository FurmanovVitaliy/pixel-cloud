// Package logs builds journalctl queries for VPS service logs and parses JSON log lines.
//
// Boundaries: pure command construction and JSON parsing; SSH transport lives in adapters/vps.
// Invariants: service names, line counts, and grep patterns are validated before command assembly.
// Errors: Command rejects unknown services, invalid line counts, or multi-line/oversized grep;
// Parse rejects malformed journalctl JSON lines.
// Concurrency: stateless and safe for concurrent use.
package logs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
)

const (
	grepMax = 200
	// OutputMax bounds what the VPS sends: 1000 journald records with their fields.
	OutputMax = 4 << 20
)

var (
	lineCounts = [...]int{100, 200, 1000}
	errorLine  = regexp.MustCompile(overview.ErrorLevel)
)

// LineCounts returns the supported line-count choices for log queries.
func LineCounts() []int {
	out := make([]int, len(lineCounts))
	copy(out, lineCounts[:])

	return out
}

// Query is what the panel asks of one service's log.
type Query struct {
	Service string
	Lines   int
	// Errors keeps only the lines with an error level.
	Errors bool
	// Grep keeps only the lines holding it, in any case.
	Grep string
}

// Line is one line of a service's log.
type Line struct {
	Time  time.Time
	Text  string
	Error bool
}

// Command returns the journalctl shell command for q. Only the search string is free text,
// escaped inside single quotes.
func Command(q Query) (string, error) {
	if !overview.HasService(q.Service) {
		return "", fmt.Errorf("no service %q", q.Service)
	}

	if !slices.Contains(lineCounts[:], q.Lines) {
		return "", fmt.Errorf("the lines: one of %v", lineCounts[:])
	}

	if len(q.Grep) > grepMax || strings.ContainsAny(q.Grep, "\n\r\x00") {
		return "", errors.New("the search: one line, up to 200 characters")
	}

	// Only the two fields the panel reads. A full journal record is several times larger
	// and slower to ship for the same lines.
	command := fmt.Sprintf(
		"journalctl CONTAINER_NAME=%s -o json --output-fields=__REALTIME_TIMESTAMP,MESSAGE --no-pager -n %d",
		overview.ContainerName(q.Service), q.Lines,
	)

	if pattern := grepPattern(q); pattern != "" {
		command += " --grep '" + strings.ReplaceAll(pattern, "'", `'\''`) + "'"
	}

	return command, nil
}

// grepPattern is journalctl's --grep expression, or empty when every line is wanted.
//
// A leading lookahead (?=.*(?:...)) makes PCRE backtrack over each message. On a busy
// service that takes tens of seconds for the same lines a direct pattern returns in a
// fraction of a second. One filter is the pattern itself. Both filters are one
// expression that matches either order, still without that lookahead.
func grepPattern(q Query) string {
	var user string
	if q.Grep != "" {
		user = "(?i:" + regexp.QuoteMeta(q.Grep) + ")"
	}

	switch {
	case user != "" && q.Errors:
		level := "(?:" + overview.ErrorLevel + ")"
		return user + ".*?" + level + "|" + level + ".*?" + user
	case user != "":
		return user
	case q.Errors:
		return overview.ErrorLevel
	default:
		return ""
	}
}

// Parse parses newline-delimited journalctl JSON records into log lines, oldest first.
func Parse(out string) ([]Line, error) {
	var lines []Line

	scanner := bufio.NewScanner(strings.NewReader(out))
	scanner.Buffer(nil, OutputMax)

	for scanner.Scan() {
		var record struct {
			Time    string          `json:"__REALTIME_TIMESTAMP"`
			Message json.RawMessage `json:"MESSAGE"`
		}

		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return nil, fmt.Errorf("journalctl gave a line that does not read: %w", err)
		}

		micro, _ := strconv.ParseInt(record.Time, 10, 64)
		text := message(record.Message)
		lines = append(lines, Line{Time: time.UnixMicro(micro).UTC(), Text: text, Error: errorLine.MatchString(text)})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// journalctl -n is oldest first. journalctl -n --grep prints the newest match
	// first, so the same lines would show up the other way around. Keep one order.
	slices.SortStableFunc(lines, func(a, b Line) int { return a.Time.Compare(b.Time) })

	return lines, nil
}

// message is journald's MESSAGE: a string, or an array of bytes when it is not UTF-8.
func message(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}

	var ints []int
	if json.Unmarshal(raw, &ints) == nil {
		b := make([]byte, len(ints))
		for i, v := range ints {
			b[i] = byte(v) //nolint:gosec // journald's bytes, 0..255
		}

		return string(b)
	}

	return string(raw)
}
