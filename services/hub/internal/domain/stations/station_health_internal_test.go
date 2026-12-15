package stations

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A station's word of itself is kept bounded: so many versions and problems, each cut on a rune's
// edge.
func TestBoundHealth(t *testing.T) {
	t.Parallel()

	versions := map[string]string{}
	problems := []string{}

	for i := range maxHealthItems + 4 {
		versions["v"+strconv.Itoa(i)] = "x"

		problems = append(problems, "p")
	}

	long := strings.Repeat("a", maxHealthText-1) + "ж"

	h := boundHealth(versions, append([]string{long}, problems...))
	assert.Len(t, h.Versions, maxHealthItems)
	assert.Len(t, h.Problems, maxHealthItems)
	assert.Equal(t, strings.Repeat("a", maxHealthText-1), h.Problems[0])

	h = boundHealth(nil, nil)
	assert.Empty(t, h.Versions)
	assert.Empty(t, h.Problems)
}
