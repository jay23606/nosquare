package building

import (
	"math"
	"strconv"

	"github.com/layer87-labs/nosquare/canon"
	"github.com/layer87-labs/nosquare/fault"
)

// shape refuses a file whose form alone would make the checks after it slow: maps with thousands of keys and rings
// with thousands of corners. Lists of objects are bounded by their own limits.
func (l *loader) shape(node *canon.Node, place string) error {
	if node == nil || node.Kind != canon.Map && node.Kind != canon.List {
		return nil
	}
	if node.Kind == canon.Map {
		if l.limits.Keys > 0 && len(node.Keys) > l.limits.Keys {
			return fault.New(fault.Limit, place, "an object has more than %d keys", l.limits.Keys)
		}
	} else if l.limits.Corners > 0 && len(node.Items) > l.limits.Corners {
		for _, item := range node.Items {
			if item.Kind != canon.Map {
				return fault.New(fault.Limit, place, "a ring or list has more than %d entries", l.limits.Corners)
			}
		}
	}
	for _, item := range node.Items {
		if err := l.shape(item, place); err != nil {
			return err
		}
	}
	return nil
}

// numbers refuses values nothing can be built with. It runs after the schema, so every number it finds is meant as one.
func (l *loader) numbers(node *canon.Node, place string) error {
	if node == nil || l.limits.Number == 0 {
		return nil
	}
	if node.Kind == canon.Number {
		if f, err := strconv.ParseFloat(node.Text, 64); err != nil || math.Abs(f) > l.limits.Number {
			return fault.New(fault.Limit, place, "the number %.40s is too large", node.Text)
		}
	}
	for _, item := range node.Items {
		if err := l.numbers(item, place); err != nil {
			return err
		}
	}
	return nil
}

// countRooms counts the rooms of a storey file before anything is done with them.
func (l *loader) countRooms(node *canon.Node, place string) error {
	if rooms := node.Get("rooms"); rooms != nil {
		l.rooms += len(rooms.Items)
	}
	if l.limits.Rooms > 0 && l.rooms > l.limits.Rooms {
		return fault.New(fault.Limit, place, "more than %d rooms", l.limits.Rooms)
	}
	return nil
}

// report adds problems. With a limit it ends the pass once there are enough of them: a file with 200,000 broken rows
// needs no 200,000 messages.
func (l *loader) report(problems fault.List) error {
	l.problems = append(l.problems, problems...)
	if l.limits.Problems > 0 && len(l.problems) >= l.limits.Problems {
		return l.problems[:l.limits.Problems]
	}
	return nil
}
