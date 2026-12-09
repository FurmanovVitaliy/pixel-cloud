// Package geo names the city and country of an IP address from a local GeoIP database. Nothing
// leaves the process: the lookup reads a MaxMind-format file (GeoLite2-City).
package geo

import (
	"net"

	"github.com/oschwald/geoip2-golang"
)

// Cities resolves addresses against an open GeoIP database. A nil *Cities knows no place, so
// auth runs the same without a database.
type Cities struct {
	db *geoip2.Reader
}

// Open loads the database at path.
func Open(path string) (*Cities, error) {
	db, err := geoip2.Open(path)
	if err != nil {
		return nil, err
	}

	return &Cities{db: db}, nil
}

// Place returns the English names of the city and the country of ip. Either is "" when it is
// unknown: no database, a loopback or private address, or no such record for the address —
// many addresses, those of hosting providers and VPNs among them, carry a country only.
func (c *Cities) Place(ip string) (city, country string) {
	if c == nil {
		return "", ""
	}

	addr := net.ParseIP(ip)
	if addr == nil || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() {
		return "", ""
	}

	record, err := c.db.City(addr)
	if err != nil {
		return "", ""
	}

	return record.City.Names["en"], record.Country.Names["en"]
}

// Close releases the database.
func (c *Cities) Close() error {
	if c == nil {
		return nil
	}

	return c.db.Close()
}
