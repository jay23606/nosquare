package survey

import (
	"bytes"
	"strings"

	"github.com/layer87-labs/nosquare/fault"
)

// weight estimates what files need in memory once they are parsed, without parsing them. 50 kB of archive can hold
// millions of tiny values, and each of them becomes a node of a hundred bytes or more. Every value needs one of the
// characters counted here in front of it. A node of YAML takes about twice the memory of one of JSON.
func weight(files map[string][]byte) int {
	total := 0
	for name, data := range files {
		n := 0
		for _, c := range []string{",", ":", "[", "{", "\n"} {
			n += bytes.Count(data, []byte(c))
		}
		if strings.HasSuffix(name, ".yaml") {
			n += bytes.Count(data, []byte("- ")) + bytes.Count(data, []byte("-\t")) + bytes.Count(data, []byte("? ")) + bytes.Count(data, []byte("\r"))
			n *= 2
		}
		total += n
	}
	return total
}

// weigh refuses files that would take too much memory. It has to run before the core sees them.
func (l Limits) weigh(files map[string][]byte) error {
	if weight(files) > l.Weight {
		return fault.New(fault.Limit, "", "the files hold too many single values")
	}
	return nil
}
