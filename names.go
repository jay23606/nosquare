package nosquare

import "slices"

// Names that lie in the directories and files of users. The first of each list is written, all of them are read: a
// building or a printed sheet from before a new name of the product stays usable.
var (
	configFiles     = []string{ConfigFile, "aufmass.yaml"}
	configKeys      = []string{ConfigKey, "aufmass"}
	geometryFormats = []string{GeometryFormat, "aufmass-geometry"}
	sheetPrefixes   = []string{SheetPrefix, "aufmass-sheet:"}
)

const (
	ConfigFile     = "nosquare.yaml"     // marks a building directory
	ConfigKey      = "nosquare"          // in ConfigFile: the versions a building works with
	GeometryFormat = "nosquare-geometry" // format of derived/geometry.json
	SheetPrefix    = "nosquare-sheet:"   // begins the keywords of a measuring sheet (PDF)
)

// ConfigFiles returns the names a ConfigFile may have, the current one first.
func ConfigFiles() []string { return slices.Clone(configFiles) }

// ConfigKeys returns the names ConfigKey may have, the current one first.
func ConfigKeys() []string { return slices.Clone(configKeys) }

// SheetPrefixes returns what the keywords of a sheet may begin with, the current one first.
func SheetPrefixes() []string { return slices.Clone(sheetPrefixes) }

// IsGeometry tells whether a file with this format is a derived geometry.
func IsGeometry(format string) bool { return slices.Contains(geometryFormats, format) }
