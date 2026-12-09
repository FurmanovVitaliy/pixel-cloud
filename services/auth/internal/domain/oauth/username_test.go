package oauth

import (
	"strconv"
	"strings"
	"testing"

	"github.com/markbates/goth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateUsername(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		user goth.User
		want string
	}{
		{"nickname wins", goth.User{NickName: "nick", FirstName: "First", LastName: "Last", Email: "e@example.com"}, "nick"},
		{"first and last, spaces made one _", goth.User{FirstName: "  First ", LastName: "Last  "}, "First_Last"},
		{"first only", goth.User{FirstName: "Solo"}, "Solo"},
		{"last only", goth.User{LastName: "Only"}, "Only"},
		{"a nickname with dashes", goth.User{NickName: "octo-cat--9"}, "octo_cat_9"},
		{"markup and control characters go", goth.User{NickName: "<script>x\x00</script>"}, "script_x_script"},
		{"too short a nickname gives way to the name", goth.User{NickName: "a-", FirstName: "Ann"}, "Ann"},
		{"cut to 50", goth.User{NickName: strings.Repeat("a", 80)}, strings.Repeat("a", 50)},
	} {
		assert.Equal(t, tc.want, generateUsername(tc.user), tc.name)
	}

	// No name at all, an email only, or only letters outside ASCII: a random name, never the email.
	for _, user := range []goth.User{{}, {Email: "nobody@example.com"}, {NickName: "Иван"}} {
		got := generateUsername(user)
		assert.True(t, strings.HasPrefix(got, "user_"), "got %q", got)
	}

	got := generateUsername(goth.User{})
	suffix, ok := strings.CutPrefix(got, "user_")
	require.True(t, ok, "got %q", got)

	n, err := strconv.Atoi(suffix)
	require.NoError(t, err)
	assert.Less(t, n, 100000)
}
