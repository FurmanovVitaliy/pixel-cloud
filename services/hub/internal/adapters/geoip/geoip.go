// Package geoip places a player's IP address on the map from a local GeoIP database.
// Nothing leaves the process: the lookup reads a MaxMind-format file (GeoLite2-City).
package geoip

import (
	"net"

	"github.com/oschwald/geoip2-golang"
)

// Locator resolves addresses against an open GeoIP database. A nil *Locator knows no place,
// so the hub picks stations by load alone without a database.
type Locator struct {
	db *geoip2.Reader
}

// Open loads the database at path.
func Open(path string) (*Locator, error) {
	db, err := geoip2.Open(path)
	if err != nil {
		return nil, err
	}

	return &Locator{db: db}, nil
}

// Locate returns the latitude and longitude of ip; ok is false when the place is unknown: no
// database, a loopback or private address, or no record for it.
func (l *Locator) Locate(ip string) (lat, lon float64, ok bool) {
	if l == nil {
		return 0, 0, false
	}

	addr := net.ParseIP(ip)
	if addr == nil || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() {
		return 0, 0, false
	}

	record, err := l.db.City(addr)
	if err != nil || (record.Location.Latitude == 0 && record.Location.Longitude == 0) {
		return 0, 0, false
	}

	return record.Location.Latitude, record.Location.Longitude, true
}

// Close releases the database.
func (l *Locator) Close() error {
	if l == nil {
		return nil
	}

	return l.db.Close()
}
