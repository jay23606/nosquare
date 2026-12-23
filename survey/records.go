package survey

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/fault"
)

const maxRecord = 16 << 20

var sheetID = regexp.MustCompile(`^[0-9a-f]{1,32}$`)

// Save records under sheets/ which number stands for which value.
func (s *Sheet) Save(ctx context.Context, store building.Store) error {
	data, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	if err := store.Write(ctx, "sheets/"+s.ID+".json", append(data, '\n')); err != nil {
		return fault.Wrap(fault.IO, "sheets", err)
	}
	if err := store.Write(ctx, "sheets/latest", []byte(s.ID+"\n")); err != nil {
		return fault.Wrap(fault.IO, "sheets/latest", err)
	}
	return nil
}

// LoadSheet reads the record of a sheet; without an id that of the latest one. Nil when there is none.
func LoadSheet(ctx context.Context, source building.Reader, id string) (*Sheet, error) {
	if id == "" {
		data, err := building.ReadFile(ctx, source, "sheets/latest", 100)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		id = strings.TrimSpace(string(data))
	}
	if !sheetID.MatchString(id) {
		return nil, fault.New(fault.Sheet, "sheet", "%q is not a sheet id", id)
	}
	data, err := building.ReadFile(ctx, source, "sheets/"+id+".json", maxRecord)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	s := &Sheet{}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fault.Wrap(fault.Parse, "sheets/"+id+".json", err)
	}
	return s, nil
}
