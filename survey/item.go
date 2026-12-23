package survey

import "github.com/layer87-labs/nosquare/observation"

// Item is one value somebody can measure. Its key is the name of the form field on the sheet, so a returned file
// maps back without any further information.
type Item struct {
	Key           string
	Group         string // side, diagonal, section, ...: decides range and wording
	Priority      int    // 1 minimal, 2 normal, 3 full
	Storey        string
	Template      observation.Observation // without value, sigma and bookkeeping
	Instrument    string
	Label         string // language neutral: corner and opening numbers, or a name from the model
	Room          string
	Opening       string
	Expected      *float64
	ExpectedSigma float64
	// Guess is shown like an expectation where only the plan speaks; nothing is judged by it.
	Guess    *float64
	Measured []*observation.Observation
	Known    bool                       // answered by something that is not an observation of this item
	Blocked  []*observation.Observation // skip and lower-bound notes
}

// IsMeasured reports whether somebody has answered the item.
func (i *Item) IsMeasured() bool { return i.Known || len(i.Measured) > 0 }
