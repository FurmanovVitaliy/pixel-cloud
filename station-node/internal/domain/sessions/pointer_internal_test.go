package sessions

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The keyboard's and the mouse's messages become the helper's lines; anything out of bounds is
// refused, as the browser is not trusted.
func TestPointerLine(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		data string
		want string
	}{
		{`{"type":"key","code":30,"down":true}`, "\x1bk 30 1"},
		{`{"type":"key","code":30,"down":false}`, "\x1bk 30 0"},
		{`{"type":"mouse","dx":-12,"dy":5}`, "\x1bm -12 5"},
		{`{"type":"button","button":3,"down":true}`, "\x1bb 3 1"},
		{`{"type":"wheel","dy":-2}`, "\x1bw -2"},
	} {
		msg, typed, err := parseMessage([]byte(tc.data))
		require.NoError(t, err)
		require.True(t, typed, tc.data)

		line, err := pointerLine(msg)
		require.NoError(t, err, tc.data)
		assert.Equal(t, tc.want, line)
	}

	for _, bad := range []string{
		`{"type":"key","code":0,"down":true}`,
		`{"type":"key","code":300,"down":true}`,
		`{"type":"mouse","dx":0,"dy":0}`,
		`{"type":"mouse","dx":99999,"dy":0}`,
		`{"type":"button","button":4,"down":true}`,
		`{"type":"wheel","dy":0}`,
		`{"type":"wheel","dy":500}`,
	} {
		msg, _, err := parseMessage([]byte(bad))
		require.NoError(t, err)

		_, err = pointerLine(msg)
		assert.ErrorIs(t, err, errBadPointer, bad)
	}
}

// A line of the keyboard is no printable text: an older helper, which types only that, drops it.
func TestPointerLineIsNoText(t *testing.T) {
	t.Parallel()

	line, err := pointerLine(inputMessage{Type: messageKey, Code: 30, Down: true})
	require.NoError(t, err)
	require.ErrorIs(t, checkText(line), errBadText)
	assert.ErrorIs(t, checkText(resetLine), errBadText)
}
