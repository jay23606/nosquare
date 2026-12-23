//go:build viewer

package viewer

import (
	"embed"
	"io/fs"
)

//go:embed dist/app/index.html dist/app/assets dist/lib/nosquare-viewer.js
var dist embed.FS

var files fs.FS = dist
