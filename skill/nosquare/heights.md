# Heights, sloped floors, ceilings

**With a cross-line laser** (best): line at about 1 m, at every corner measure down to the floor and up to the ceiling:
observations `height_below_line` and `height_above_line` (`nosquare obs add`).

**Without**: clear height at each corner (laser on the floor, pointing up), floors assumed level and walls plumb.
Then the sheet's "spirit level" fields: lay the 1 m level on the floor from the first corner named towards the second,
lift the lower end until the bubble is centred, measure the gap. Enter in cm (0,5 = 5 mm), plus if the second point is
higher. A wall: hold the level upright, plus if the top leans out. Floor steps at doors and the storey height
(stairwell) have their own fields.

**Beams**: `underside` is floor to the lowest face of the beam, plus its width and depth. A light in or on the beam:
ask for its distance from one end of the beam and record it as a `position`.
**Exposed joists, ceiling not yet closed**: measure floor to underside of the joists, spacing centre to centre, and
floor to the boards above as the clear height. The later ceiling stays a layer with `state: planned`.
