package stations

import (
	"fmt"
	"math/rand/v2"
	"sync"

	"github.com/google/uuid"
)

// Generator makes the ids of sessions and commands and the names of stations.
type Generator struct {
	allNames []string
	once     sync.Once
	mu       sync.Mutex
	index    int
	pass     int
}

// NewIdentityGenerator creates an identity generator.
func NewIdentityGenerator() *Generator {
	return &Generator{
		allNames: make([]string, 0),
		index:    0,
		pass:     0,
	}
}

// GenerateID returns a new random UUID.
func (ig *Generator) GenerateID() string {
	return uuid.New().String()
}

// GenerateName returns the next station name.
func (ig *Generator) GenerateName() string {
	ig.once.Do(ig.initialize)

	ig.mu.Lock()
	defer ig.mu.Unlock()

	if ig.index >= len(ig.allNames) {
		ig.index = 0
		ig.pass++
	}

	name := ig.allNames[ig.index]
	ig.index++

	if ig.pass > 0 {
		name = fmt.Sprintf("%s_%d", name, ig.pass)
	}

	return name
}

func (ig *Generator) initialize() {
	adjectives := []string{
		"adoring", "agitated", "amazing", "angry", "awesome", "blissful", "boring", "brave",
		"charming", "clever", "compassionate", "competent", "confident", "cool", "cranky",
		"determined", "distracted", "dreamy", "eager", "ecstatic", "elated", "elegant", "eloquent",
		"epic", "exciting", "fervent", "festive", "flamboyant", "focused", "friendly", "frosty",
		"funny", "gallant", "gifted", "goofy", "gracious", "great", "happy", "hopeful", "hungry",
		"infallible", "inspiring", "intelligent", "interesting", "jolly", "jovial", "keen", "kind",
		"laughing", "loving", "lucid", "magical", "marvelous", "modest", "musing", "mystifying",
		"naughty", "nervous", "nifty", "nostalgic", "objective", "optimistic", "peaceful",
		"pedantic", "pensive", "practical", "priceless", "quirky", "quizzical", "recursing",
		"relaxed", "reverent", "romantic", "sad", "serene", "sharp", "silly", "sleepy",
		"stoic", "stupefied", "suspicious", "sweet", "tender", "thirsty", "trusting", "unruffled",
		"upbeat", "vibrant", "vigilant", "vigorous", "wizardly", "wonderful", "xenodochial",
		"youthful", "zealous", "zen",
	}

	scientists := []string{
		"archimedes", "aristotle", "bohr", "curie", "darwin", "einstein", "euclid", "fermat",
		"fourier", "galileo", "gauss", "hawking", "hypatia", "kepler", "mendel", "morse",
		"newton", "noether", "pasteur", "plato", "tesla", "thompson", "turing", "volta",
	}

	for _, adj := range adjectives {
		for _, sci := range scientists {
			ig.allNames = append(ig.allNames, fmt.Sprintf("%s_%s", adj, sci))
		}
	}

	// The names are no secret: the hub knows a station by the address it registered from.
	rand.Shuffle(len(ig.allNames), func(i, j int) { //nolint:gosec // G404: an order of names, not a secret
		ig.allNames[i], ig.allNames[j] = ig.allNames[j], ig.allNames[i]
	})
}
