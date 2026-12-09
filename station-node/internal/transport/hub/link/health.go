package link

// Health is what the station tells the hub of itself at registration: what it runs on and, in a
// sentence each, what of it is not ready.
type Health struct {
	Versions map[string]string
	Problems []string
}
