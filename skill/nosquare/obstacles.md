# Furnished rooms: what cannot be measured as asked

Aim: under a minute per obstacle. Offer the alternative at once, do not discuss.

## Corner or diagonal blocked
- Value field `b` (or dictated "blocked"): recorded, not asked again. `300 b`: at least 300, kept as a bound only.
- Alternative: a mark on a free wall at a known distance from a corner, then measure from the mark:
  `nosquare point add --room kitchen --wall 1-2 --at 50 --to 3` (50 cm from corner 1 towards 2), then
  `nosquare plan --rooms kitchen --missing-only`.
- Without a diagonal the room shape rests on the plan. Say so.

## Measured between other things
Example "stair edge to wall instead of corner to corner". In a values file:
`{"17": {"value": "150", "from": "2", "to": "wall:3-4"}}` (perpendicular from point 2 to the wall between 3 and 4) or
`"to": "1a"` (another point of that room). A point that does not exist yet: `nosquare point add` first.
If neither end is a point or wall of the model, ask which corner or wall it was; do not record it.

## A thing on no plan (chimney, column, kitchen unit)
`nosquare obs parse "chimney 34 deep, 59 wide, 3.10 from the back wall to its outer side"` returns what was understood
and at most one `question`. Find the wall numbers from the sheet's plan and the photo; say which wall you took.
Then:
`nosquare fixture add --room living --type core:chimney --wall 2-3 --from-corner 2 --distance 310 --edge far --width 59 --depth 34`
`far`: the distance reaches the far side of the thing; `near`: its near side. Sizes read from a photo: `--assumed`,
and `--evidence <photo file>`. Never state an estimate as measured.
