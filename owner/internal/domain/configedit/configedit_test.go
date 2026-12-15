package configedit

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const authYAML = `app:
  name: sso-service
jwt:
  secret: 'abc+def/ghi' # signs the access tokens
  a_token_ttl: 15m
db:
  password: 'pg-pass'
redis:
  password: "redis-pass"
  key: /tls/hub.key
empty:
  secret: ''
other:
  hmac_key: plain-value # no quotes
# password: in a comment stays
`

func TestMask_YAML(t *testing.T) {
	t.Parallel()

	shown, hidden := Mask(authYAML, FormatYAML)

	assert.Equal(t, []string{"abc+def/ghi", "pg-pass", "redis-pass", "plain-value"}, hidden)
	assert.Contains(t, shown, "  secret: '‹hidden:1›' # signs the access tokens\n")
	assert.Contains(t, shown, "  password: '‹hidden:2›'\n")
	assert.Contains(t, shown, `  password: "‹hidden:3›"`)
	assert.Contains(t, shown, "  key: /tls/hub.key\n")
	assert.Contains(t, shown, "a_token_ttl: 15m\n")
	assert.Contains(t, shown, "  secret: ''\n")
	assert.Contains(t, shown, "  hmac_key: ‹hidden:4› # no quotes\n")
	assert.Contains(t, shown, "# password: in a comment stays\n")

	for _, v := range hidden {
		assert.NotContains(t, shown, v)
	}

	back, err := Unmask(shown, hidden)
	require.NoError(t, err)
	assert.Equal(t, authYAML, back) //nolint:testifylint // full config text comparison
}

func TestMask_OtherFormats(t *testing.T) {
	t.Parallel()

	shown, hidden := Mask("bind 127.0.0.1\nrequirepass s3cret\n", FormatSpace)
	assert.Equal(t, "bind 127.0.0.1\nrequirepass ‹hidden:1›\n", shown)
	assert.Equal(t, []string{"s3cret"}, hidden)

	shown, hidden = Mask("use-auth-secret\nstatic-auth-secret=xyz\nrealm=example.com\n", FormatEqual)
	assert.Equal(t, "use-auth-secret\nstatic-auth-secret=‹hidden:1›\nrealm=example.com\n", shown)
	assert.Equal(t, []string{"xyz"}, hidden)
}

func TestMask_EscapedQuotes(t *testing.T) {
	t.Parallel()

	src := "password: \"a\\\"b\\\\\"\ntoken: 'c''d'\n"
	shown, hidden := Mask(src, FormatYAML)
	assert.Equal(t, "password: \"‹hidden:1›\"\ntoken: '‹hidden:2›'\n", shown)
	assert.Equal(t, []string{`a\"b\\`, "c''d"}, hidden)

	back, err := Unmask(shown, hidden)
	require.NoError(t, err)
	assert.Equal(t, src, back)
}

func TestUnmask_RefusesUnknownMark(t *testing.T) {
	t.Parallel()

	_, err := Unmask("secret: ‹hidden:2›", []string{"one"})
	require.Error(t, err)
}

func TestCheckSpaces(t *testing.T) {
	t.Parallel()

	was := "app:\n  name: hub \nport: 1\n"

	require.NoError(t, CheckSpaces(was, was))
	require.NoError(t, CheckSpaces(was, "app:\n  name: hub \nport: 2\n"), "the old line keeps its space")

	err := CheckSpaces(was, "app:\n  name: hub \nport: 2 \n")
	require.ErrorContains(t, err, "line 3 ends in a space")

	err = CheckSpaces(was, "app:\n  name: hub \nport:\u00a02\nhost: a\u200bb\tx\t\n")
	require.ErrorContains(t, err, "line 3 has a no-break or invisible space")
	require.ErrorContains(t, err, "line 4 ends in a space")
}

func TestPresentAndPrepareEdit(t *testing.T) {
	t.Parallel()

	f, ok := File("auth")
	require.True(t, ok)
	assert.Equal(t, "yaml", f.Lang())

	_, ok = File("nope")
	assert.False(t, ok)
	assert.Len(t, Services(), 7)

	caddy, ok := File("caddy")
	require.True(t, ok)
	assert.Equal(t, "caddy", caddy.Lang())

	redis, ok := File("redis-auth")
	require.True(t, ok)
	assert.Equal(t, "conf", redis.Lang())

	redisHub, ok := File("redis-hub")
	require.True(t, ok)
	assert.Equal(t, "conf", redisHub.Lang())

	cfg := Present("auth", f, authYAML)
	assert.Equal(t, 4, cfg.Hidden)
	assert.Equal(t, "yaml", cfg.Lang)

	_, _, err := PrepareEdit("auth", f, authYAML, "wrong", cfg.Text)
	require.ErrorIs(t, err, ErrConfigChanged)

	_, _, err = PrepareEdit("auth", f, authYAML, cfg.Sum, "secret: ‹hidden:99›")
	require.Error(t, err)

	_, _, err = PrepareEdit("auth", f, authYAML, cfg.Sum, cfg.Text+" ")
	require.Error(t, err)

	_, _, err = PrepareEdit("auth", f, authYAML, cfg.Sum, "app: [unclosed")
	require.Error(t, err)

	_, written, err := PrepareEdit("auth", f, authYAML, cfg.Sum, cfg.Text)
	require.NoError(t, err)
	assert.False(t, written.Changed)

	hubFile, _ := File("hub")
	_, written, err = PrepareEdit("hub", hubFile, "mode: steam\n", SHA256Hex("mode: steam\n"), "mode: circle\n")
	require.NoError(t, err)
	assert.True(t, written.Changed)
	assert.Equal(t, "circle", written.NewMode)
	assert.Equal(t, "circle", HubMode("bad: [yaml"))

	assert.Contains(t, WriteInPlaceCommand("/f", "a", "b"), "sha256sum -c")

	shown, hidden := Mask("password: \"unclosed\n", FormatYAML)
	assert.Equal(t, []string{`"unclosed`}, hidden)
	assert.Contains(t, shown, "‹hidden:1›")

	_, v, _ := splitValue("", FormatYAML)
	assert.Empty(t, v)

	err = CheckSpaces("", strings.Repeat("x \n", 6))
	require.ErrorContains(t, err, "1 more")
}
