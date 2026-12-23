// Package skill holds the instructions for an AI agent that helps with a survey, built into the program.
package skill

import "embed"

// Files are the files of the skill, below `nosquare/`.
//
//go:embed nosquare/*.md
var Files embed.FS
