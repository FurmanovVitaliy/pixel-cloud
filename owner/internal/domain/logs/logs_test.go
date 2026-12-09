package logs

import (
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommand(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		q    Query
		want string
	}{
		{Query{Service: "hub", Lines: 200}, "journalctl CONTAINER_NAME=pixel-cloud-hub-1 -o json --no-pager -n 200"},
		{
			Query{Service: "caddy", Lines: 100, Errors: true},
			"journalctl CONTAINER_NAME=pixel-cloud-caddy-1 -o json --no-pager -n 100 --grep '(?=.*(?:" + overview.ErrorLevel + "))'",
		},
		{
			Query{Service: "auth", Lines: 1000, Grep: "a'b; $(x)"},
			`journalctl CONTAINER_NAME=pixel-cloud-auth-1 -o json --no-pager -n 1000 --grep '(?=.*(?i:a'\''b; \$\(x\)))'`,
		},
	} {
		command, err := Command(tc.q)
		require.NoError(t, err)
		assert.Equal(t, tc.want, command)
	}
}

func TestCommand_Refuses(t *testing.T) {
	t.Parallel()

	for _, q := range []Query{
		{Service: "evil", Lines: 100},
		{Service: "hub; reboot", Lines: 100},
		{Service: "hub", Lines: 7},
		{Service: "hub", Lines: 100, Grep: strings.Repeat("x", 201)},
		{Service: "hub", Lines: 100, Grep: "a\nb"},
	} {
		_, err := Command(q)
		require.Error(t, err, q)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	out := `{"__REALTIME_TIMESTAMP":"1735787045482719","MESSAGE":"{\"level\":\"INFO\",\"msg\":\"up\"}","PRIORITY":"3"}
{"__REALTIME_TIMESTAMP":"1735787046000000","MESSAGE":"2025-01-02 03:04:06 UTC [27] FATAL:  no such role","PRIORITY":"3"}
{"__REALTIME_TIMESTAMP":"1735787047000000","MESSAGE":[104,105]}
`

	lines, err := Parse(out)
	require.NoError(t, err)
	require.Len(t, lines, 3)

	assert.Equal(t, time.UnixMicro(1735787045482719).UTC(), lines[0].Time)
	assert.False(t, lines[0].Error, "stderr is not an error by itself")
	assert.True(t, lines[1].Error)
	assert.Equal(t, "hi", lines[2].Text, "journald gives a message that is not UTF-8 as bytes")

	lines, err = Parse(`{"__REALTIME_TIMESTAMP":"1735787047000000","MESSAGE":{"nested":1}}`)
	require.NoError(t, err)
	assert.Equal(t, `{"nested":1}`, lines[0].Text)

	_, err = Parse("not json")
	require.Error(t, err)
	assert.Equal(t, []int{100, 200, 1000}, LineCounts())
}
