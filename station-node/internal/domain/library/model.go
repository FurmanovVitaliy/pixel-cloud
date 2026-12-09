package library

// Game is the game.
type Game struct {
	ID   string `json:"id" bson:"_id,omitempty"`
	Name string `json:"name" bson:"name"`
	Path string `json:"-" bson:"path"`
	// Folder is the name of the game's folder, cleaned as Name is; the hub looks the game up
	// by both.
	Folder string `json:"-" bson:"-"`
	// SteamAppID is the game's Steam app id, and Library the Steam library it is installed
	// in (the directory with steamapps/); both only for a game of the steam scanner.
	SteamAppID  uint32   `json:"-" bson:"-"`
	Library     string   `json:"-" bson:"-"`
	URL         string   `json:"url,omitempty" bson:"url"`
	Poster      string   `json:"poster,omitempty" bson:"logo"`
	Platform    string   `json:"platform,omitempty" bson:"platform"`
	Rating      float32  `json:"rating,omitempty" bson:"rating"`
	Summary     string   `json:"summary,omitempty" bson:"summary"`
	Trailers    []string `json:"trailers,omitempty" bson:"trailers"`
	Screenshots []string `json:"screenshots,omitempty" bson:"screenshots"`
	Genres      []string `json:"genres,omitempty" bson:"genres"`
	ReleaseDate int32    `json:"release,omitempty" bson:"releaseDate"`
	AgeRating   string   `json:"age_rating,omitempty" bson:"ageRating"`
	Publisher   string   `json:"publisher,omitempty" bson:"publisher"`
	Developer   string   `json:"developer,omitempty" bson:"developer"`
}
