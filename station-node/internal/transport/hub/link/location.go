package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Location is where the station is: the hub sends a player to the station nearest them. The zero
// Location is an unknown place; the hub keeps it at (0,0) and still sends players to it.
type Location struct {
	Country  string  `json:"country"`
	Region   string  `json:"regionName"`
	City     string  `json:"city"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Timezone string  `json:"timezone"`
}

// Known reports whether the place is set.
func (l Location) Known() bool {
	return l.City != "" || l.Country != "" || l.Lat != 0 || l.Lon != 0
}

// Locator says where the station is: the place its owner wrote in the configuration, or else the
// answer of a lookup service, if the owner named one. Without either the place is unknown: the
// station sends its address to no one it was not told to.
type Locator struct {
	Fixed Location
	// LookupURL answers a GET over HTTPS with the place of the address it came from, as ip-api's
	// JSON (country, regionName, city, lat, lon, timezone).
	LookupURL string
	Client    *http.Client
}

// lookupTimeout bounds the lookup; a station starts without its place rather than wait.
const lookupTimeout = 10 * time.Second

// maxLookupAnswer bounds the lookup's answer; ip-api's is a few hundred bytes.
const maxLookupAnswer = 64 << 10

// Locate returns the station's place, or an error when the lookup failed.
func (l Locator) Locate(ctx context.Context) (Location, error) {
	if l.Fixed.Known() || l.LookupURL == "" {
		return l.Fixed, nil
	}

	if !strings.HasPrefix(l.LookupURL, "https://") {
		return Location{}, errors.New("location lookup: only over https")
	}

	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.LookupURL, http.NoBody)
	if err != nil {
		return Location{}, fmt.Errorf("location lookup: %w", err)
	}

	client := l.Client
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return Location{}, fmt.Errorf("location lookup: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return Location{}, fmt.Errorf("location lookup: status %d", resp.StatusCode)
	}

	var place Location
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxLookupAnswer)).Decode(&place); err != nil {
		return Location{}, fmt.Errorf("location lookup: %w", err)
	}

	return place, nil
}
