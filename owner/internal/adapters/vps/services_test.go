package vps

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/configedit"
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

func TestWriteConfig(t *testing.T) {
	t.Parallel()

	read := "cat '/srv/pixel-cloud/config/auth.yaml'"
	fake := &fakeSSH{Answers: map[string]string{read: authYAML}}

	cfg, err := ReadConfig(context.Background(), fake, "auth")
	require.NoError(t, err)
	assert.Equal(t, 4, cfg.Hidden)

	edited := strings.Replace(cfg.Text, "name: sso-service", "name: sso", 1)
	edited = strings.Replace(edited, "'‹hidden:2›'", "'new-pg'", 1)

	written, err := WriteConfig(context.Background(), fake, "auth", cfg.Sum, edited)
	require.NoError(t, err)
	assert.Equal(t, configedit.Written{Changed: true}, written)

	want := strings.Replace(strings.Replace(authYAML, "name: sso-service", "name: sso", 1), "'pg-pass'", "'new-pg'", 1)
	write := configedit.WriteInPlaceCommand("/srv/pixel-cloud/config/auth.yaml", configedit.SHA256Hex(authYAML), configedit.SHA256Hex(want))

	assert.Equal(t, []string{read, read, write}, fake.Commands)
	assert.Equal(t, want, string(fake.Stdin[write]))
}

func TestWriteConfig_HubMode(t *testing.T) {
	t.Parallel()

	read := "cat '/srv/pixel-cloud/config/hub.yaml'"
	hubYAML := "app:\n  name: hub\nmode: steam # the owner's choice\n"

	for _, tc := range []struct{ edited, mode string }{
		{"app:\n  name: hub\nmode: circle\n", "circle"},
		{"app:\n  name: hub\n", "circle"},
		{"app:\n  name: hub2\nmode: steam\n", ""},
	} {
		fake := &fakeSSH{Answers: map[string]string{read: hubYAML}}

		written, err := WriteConfig(context.Background(), fake, "hub", configedit.SHA256Hex(hubYAML), tc.edited)
		require.NoError(t, err)
		assert.Equal(t, configedit.Written{Changed: true, NewMode: tc.mode}, written, tc.edited)
	}
}

func TestWriteConfig_Refuses(t *testing.T) {
	t.Parallel()

	read := "cat '/srv/pixel-cloud/config/auth.yaml'"
	fake := &fakeSSH{Answers: map[string]string{read: authYAML}}

	_, err := WriteConfig(context.Background(), fake, "auth", configedit.SHA256Hex("another"), authYAML)
	require.ErrorIs(t, err, configedit.ErrConfigChanged)

	_, err = WriteConfig(context.Background(), fake, "auth", configedit.SHA256Hex(authYAML), "app: [unclosed")
	require.Error(t, err)

	_, err = WriteConfig(context.Background(), fake, "postgres", "", "")
	require.Error(t, err)

	shown, _ := configedit.Mask(authYAML, configedit.FormatYAML)
	written, err := WriteConfig(context.Background(), fake, "auth", configedit.SHA256Hex(authYAML), shown)
	require.NoError(t, err)
	assert.False(t, written.Changed)

	assert.Equal(t, []string{read, read, read}, fake.Commands)

	_, err = WriteConfig(context.Background(), fake, "auth", configedit.SHA256Hex(authYAML), strings.Replace(shown, "name: sso-service", "name: sso ", 1))
	require.ErrorContains(t, err, "nothing written")
	assert.Equal(t, []string{read, read, read, read}, fake.Commands, "nothing is written")
}

func TestRestartService(t *testing.T) {
	t.Parallel()

	fake := &fakeSSH{Fail: map[string]error{}}
	require.NoError(t, RestartService(context.Background(), fake, "hub"))
	assert.Equal(t, []string{"docker restart -t 20 pixel-cloud-hub-1"}, fake.Commands)

	require.Error(t, RestartService(context.Background(), fake, "hub; reboot"))

	fake.Fail["docker restart -t 20 pixel-cloud-auth-1"] = errors.New("exit 1")
	require.Error(t, RestartService(context.Background(), fake, "auth"))
}
