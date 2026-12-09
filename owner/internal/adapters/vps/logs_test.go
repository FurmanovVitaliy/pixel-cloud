package vps

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/logs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type logShell struct {
	out     string
	command string
}

func (s *logShell) Run(_ context.Context, command string, _ io.Reader, stdout, _ io.Writer) error {
	s.command = command
	_, err := io.WriteString(stdout, s.out)

	return err
}

func TestLogs_Refuses(t *testing.T) {
	t.Parallel()

	for _, q := range []logs.Query{
		{Service: "evil", Lines: 100},
		{Service: "hub; reboot", Lines: 100},
		{Service: "hub", Lines: 7},
		{Service: "hub", Lines: 100, Grep: strings.Repeat("x", 201)},
		{Service: "hub", Lines: 100, Grep: "a\nb"},
	} {
		sh := &logShell{}
		_, err := Logs(t.Context(), sh, q)
		require.Error(t, err, q)
		assert.Empty(t, sh.command, "nothing is run for %v", q)
	}
}

func TestLogs_Parse(t *testing.T) {
	t.Parallel()

	sh := &logShell{out: `{"__REALTIME_TIMESTAMP":"1735787045482719","MESSAGE":"{\"level\":\"INFO\",\"msg\":\"up\"}","PRIORITY":"3"}
{"__REALTIME_TIMESTAMP":"1735787046000000","MESSAGE":"2025-01-02 03:04:06 UTC [27] FATAL:  no such role","PRIORITY":"3"}
{"__REALTIME_TIMESTAMP":"1735787047000000","MESSAGE":[104,105]}
`}

	lines, err := Logs(t.Context(), sh, logs.Query{Service: "postgres", Lines: 100})
	require.NoError(t, err)
	require.Len(t, lines, 3)

	assert.Equal(t, time.UnixMicro(1735787045482719).UTC(), lines[0].Time)
	assert.False(t, lines[0].Error, "stderr is not an error by itself")
	assert.True(t, lines[1].Error)
	assert.Equal(t, "hi", lines[2].Text, "journald gives a message that is not UTF-8 as bytes")
}
