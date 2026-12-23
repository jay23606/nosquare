---
title: Measuring a house
description: What to measure, in which order, and what to do about furniture, crooked walls and missing tools.
---

You need a laser distance meter, a folding rule and a spirit level. A cross-line laser is nice to have, not required.

## The sheet

`nosquare plan my-house` writes a PDF. [Open a sample sheet](../../measuring-sheet.pdf) for two rooms of the [old terraced house](../../demo/terraced-house/).

![Sheet page with two rooms: a small plan with numbered corners on the left, fields for walls, diagonals, sections and heights on the right](../../../assets/measuring-sheet.webp)

- Red numbers are corners, clockwise. Blue ones are doors and windows.
- Values are in centimetres. The grey number is what the program expects. If you write metres by habit, it notices and asks.
- Unsure? Leave the field empty. Write `b` for blocked and `~` for approximate.

Three ways to bring the values back:

| Way | How |
|---|---|
| Fill in the PDF | on a tablet, then `nosquare obs import filled.pdf` |
| Dictate | "Kitchen: 370, 196, 370, 197, 419, 420, height 245" |
| Paper and photo | the AI reads the numbers and repeats them to you before anything is stored |

A value that looks wrong is held back until you confirm it, for example 342 where 324 was expected.

## One room

1. **Walls.** Corner to corner, about one metre above the floor, plaster to plaster.
2. **Both diagonals.** They fix the shape. Without them a room is only four lengths that can fold like a carpenter's rule.
3. **Sections along the walls.** Corner to door, door, door to corner. The sum must match the whole wall, and that catches many misread numbers.
4. **Heights.** Floor to ceiling, in every corner if the floor or the ceiling looks off.
5. **Doors and windows.** Width, height, sill.

Count on 17 to 21 measurements for a room, more with many windows.

## Measure at the doors

Rooms are measured from the inside. Only the doors tell the program how one room sits next to the other, so a few measurements there matter more than anything else:

- **Wall thickness at both edges of the door**, not just at one.
- **Two crosswise distances through the open door**: from the left edge in this room to the right edge in the next, and the other way round.

In the [accuracy study](../accuracy/) this made the difference between 41 mm and 5.5 mm of error across a storey, for 28 extra measurements.

The sheet has a field for each of them: `6a` and `6b` are the two edges of opening 6, `6a–6b` is a crosswise distance. A door only helps once all its values are there, so finish one before you start the next.

## Little time

1. The walls of every room, and one height each. That is enough to look at the house in 3D.
2. One diagonal per room.
3. Door by door the full set: along the wall on both sides, thickness at both edges, crosswise.

`nosquare status` says whether the survey is good enough for a 3D view or for a drawing, and names the next measurements that help most.

## Furnished rooms

Nobody empties a living room for this.

- **A corner is behind a wardrobe.** Set a mark on a free part of the wall at a known distance from a corner and measure from there. `nosquare point add` creates the mark, and the next sheet asks for the right diagonal.
- **You can only reach the furniture.** Write `300 b`: at least 300, the wall is farther away. It is stored as a limit, not as a length.
- **Something is on no plan**, for example a chimney. Say it in one sentence: "chimney 34 deep, 59 wide, 3.10 from the back wall". `nosquare fixture add` puts it into the room.

A blocked corner is not a crooked house. Without a diagonal the shape of a room rests on the plan, and the program says that.

## Crooked houses

Nothing special to do. Corners are free points, so an angle of 86 degrees is simply what comes out.

- **Bulging wall.** Stretch a string along the wall and measure the gap at the edges of the doors and windows. This matters: a bulge of 10 mm that nobody measures is the main reason for wrong results in old houses.
- **Leaning wall.** Hold the spirit level upright and measure the gap at the top.
- **Sloping floor.** Lay the level on the floor, lift the lower end until the bubble is centred, measure the gap.
- **Step between two rooms.** Measure it at the door.

The program reports what is unusual and asks if the house is really like that. After a yes it stops asking.

## Without a cross-line laser

Floors count as level and walls as plumb until you say otherwise. These are written down as assumptions, visible in the data, and each spirit-level reading replaces one of them. Measure the clear height in the corners, the steps at the doors and the height of a storey in the stairwell.

With a cross-line laser you get more: one measurement down and one up at every corner give you the slope of floor and ceiling without assuming anything.

## An open wall

Take the chance. Photograph pipes and cables with a folding rule in the picture, and measure the distance to a corner and to the floor. Once the plasterboard is on, this photo is worth more than any drawing.

The full method, with instrument errors and checks, is in the [survey method](../../reference/survey-method/).
