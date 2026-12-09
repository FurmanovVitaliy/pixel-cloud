package library

import "errors"

// ErrHashNotFound means no scan has stored the catalogs' hash yet.
var ErrHashNotFound = errors.New("global hash not found")

// HashRecord is the glabal hash record.
type HashRecord struct {
	ID   string `json:"id" bson:"_id"`
	Hash string `json:"hash" bson:"hash"`
}
