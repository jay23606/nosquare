package viewer

import "io/fs"

// Library returns the web component as one JavaScript module, for programs that have pages of their own.
func Library() ([]byte, error) {
	dist, err := built()
	if err != nil {
		return nil, err
	}
	return fs.ReadFile(dist, "lib/nosquare-viewer.js")
}
