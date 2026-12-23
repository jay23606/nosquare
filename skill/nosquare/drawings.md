# A new building from its drawings


For structural or architectural drawings with dimension chains. Nothing is measured; you read, the person confirms.

1. `nosquare init <directory>`, then one YAML sheet per drawing. Format and an example: `docs/from-drawings.md` in the
   repository; `nosquare draft` refuses what does not fit and names the place.
2. Read the title block first: number, revision, date. Then ask, or read from the legend, whether the chains are
   **raw** (masonry) or **finished**. Structural drawings are raw. Never mix both in one sheet.
3. Type the chains exactly as drawn, each with its total. Do not correct a chain that does not add up.
4. Rooms by the marks of the chains, then the list of wall thicknesses, then openings by their marks.
5. Read back per chain: "x, bottom: 300, 4000, 175, 3000, 300, total 7775". Write the sheet after a yes.
6. `nosquare draft sheet.yaml <directory>`. Go through every line that starts with `look at:` with the person: a gap that is
   no wall is a shaft, a niche or a misread number. Never add a thickness only to make the message disappear.
7. `nosquare derive`, `nosquare check`.

| You see | You do |
|---|---|
| a number you cannot read, or two drawings that contradict | an entry under `questions`; it stays in `check` until it is answered |
| `chain_not_closed` | read the chain again; when it is really drawn like that, ask the planner |
| `drawing_difference` | name both values and both dates; the later one is in use |
| `... walls fit; name the side` | add `side: north` (+y on the sheet) to the opening |
| `raw_height_not_convertible` | ask for floor build-up and ceiling lining of the storey |

A new revision is a new sheet with the same number, never an edit of the old one. `--replace` is only for your own typing
errors. Rafters, beams, stairs and holes in slabs are written into `model/elements/` afterwards.

As soon as somebody measures on site, continue with the loop in [SKILL.md](SKILL.md).
