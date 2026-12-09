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

	command := fmt.Sprintf("journalctl CONTAINER_NAME=%s -o json --no-pager -n %d", overview.ContainerName(q.Service), q.Lines)

	// Both filters are lookaheads, so one --grep holds them.
	var pattern string
	if q.Grep != "" {
		pattern += "(?=.*(?i:" + regexp.QuoteMeta(q.Grep) + "))"
	}

	if q.Errors {
		pattern += "(?=.*(?:" + overview.ErrorLevel + "))"
	}

	if pattern != "" {
		command += " --grep '" + strings.ReplaceAll(pattern, "'", `'\''`) + "'"
	}

	return command, nil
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

	return lines, scanner.Err()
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
