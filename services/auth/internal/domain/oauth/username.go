package oauth

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"unicode"

	"github.com/markbates/goth"
)

// generateUsername names an account an OAuth login made: the provider's nickname, or first and last
// name, in the form a registered name has (letters, digits and _, 3 to 50). Never the email: the
// name is shown to others.
func generateUsername(userInfo goth.User) string {
	for _, candidate := range []string{userInfo.NickName, userInfo.FirstName + " " + userInfo.LastName} {
		if name := usernameOf(candidate); name != "" {
			return name
		}
	}

	// A name a login without one gets for a start; the player changes it. Not a secret.
	return "user_" + strconv.Itoa(rand.IntN(100000)) //nolint:gosec // G404: not a secret
}

// usernameOf keeps the ASCII letters and digits of s, a run of anything else becoming one _, cut
// to 50; "" when fewer than 3 are left.
func usernameOf(s string) string {
	var b strings.Builder

	for _, r := range s {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}

	name := strings.TrimRight(b.String(), "_")
	if len(name) > 50 {
		name = strings.TrimRight(name[:50], "_")
	}

	if len(name) < 3 {
		return ""
	}

	return name
}
