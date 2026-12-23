# Phase 0 results: does a layperson's survey determine a crooked storey?

Status 2026-12-23. All numbers are **measured on synthetic houses**, none on a real building.

**Verdict: the guiding rule holds, with two conditions.** All acceptance criteria are met on 200 random storeys, but only after adding measurements at the doors that survey-workflow.md does not ask for, and only while walls are straight within a few millimetres or their bulge is measured.

## Setup

- 200 storeys, seeds 0 to 199. Six rooms each (five quadrilaterals, one L-shape), wall axes askew by up to 120 mm per end, one inner wall tapering between 150 and 300 mm, 5 to 7 doors, at least one window per outside wall. The solver was developed on seeds from 10000 on; it was not changed after the acceptance run.
- Noise 1 σ: laser 3 mm, folding rule 2 mm (lengths below 2 m), values read to 1 mm. Opening edges lie 2 mm (1 σ) off the straight wall; the solver assumes 3 mm.
- The solver sees topology and measurements only. Start values come from triangles; the ring order rules out mirrored and folded solutions.
- Gross errors, 200 of each kind per protocol: transposed digits, wrong end point, 100 mm off, 30 to 60 mm off, factor ten. Every error is at least 30 mm. The expectation window of the workflow is **not** used, so practice should do better.

| Protocol | Contents |
|---|---|
| `written` | The table in survey-workflow.md section 3 taken literally: sides, diagonals, chains, one thickness per opening, outside lengths |
| `linked` | `written` + thickness at both edges of every opening + both crosswise distances through every open door |
| `recommended` | `linked` + one brace per room (opening edge to a far corner) + one subtotal on walls with two openings + every visible diagonal in rooms with more than four corners |

## Results

| Criterion | Target | `written` | `linked` | `recommended` |
|---|---|---|---|---|
| Corner error within a room, RMS | ≤ 5 mm | 2.2 | **2.1** | 2.0 |
| same, p95 / worst corner | report | 3.9 / 7.3 | 3.8 / 8.9 | 3.6 / 6.9 |
| Corner error over the whole storey, RMS / p95 | report | 41 / 82 | 5.5 / 10.2 | 5.7 / 10.0 |
| One gross error, guilty in top three | ≥ 90 % | **83.6 % (missed)** | **97.4 %** | 99.6 % |
| same, guilty ranked first | report | 50.3 % | 85.5 % | 87.3 % |
| Two errors at once, both named (anywhere / same room) | report | 77 / 78 % | 91 / 86 % | 99 / 99 % |
| False alarms per 100 clean measurements | ≤ 1 | 0.29 | **0.22** | 0.17 |
| Storeys that stay undetermined | 0 | 92.5 % | 0 | 0 |
| Measurements per storey | report | 126 | 154 | 164 |

- **Loose rooms** (`linked`, 1200 cases, random sides and diagonals removed until the room can move): reported in 100 %, the named measurements close the gap in 100 %, no report one step earlier in 100 %. In 0.8 % a named diagonal is blocked by a corner in reality.
- **Uncertainty is honest:** 95.4 % of the corner distances lie within the predicted 2 σ (`linked`, 95 % expected).
- **No folded and no unconverged solution** in the 200 `linked` storeys. On `written` surveys, where rooms can move, 5 parts folded and 23 of 200 did not converge.
- **Reproducible:** a second full `linked` run gave the same figures; the test suite compares two result files byte by byte.
- A false alarm per 450 measurements still means one in 15 % of clean storeys.

Two errors are counted as found when each is among the top three of some finding.

![Clean survey](phase-0/clean.png)
![One wrong value found and left out](phase-0/one-error.png)
![Two wrong values](phase-0/two-errors.png)

## How many measurements, and which one helps most

A quadrilateral needs on average 17 measurements inside the room (9 to 22, depending on openings), an L-shape 21. With thicknesses, crosswise distances and outside lengths the storey comes to about 26 per room. The 12 to 15 per room expected before are too low.

1. **Crosswise distances and the second thickness at a door help most.** Without them the next room can slide along the wall: storey error 41 mm instead of 5.5 mm for 28 more measurements per storey.
2. **The subtotal is the cheapest gain in localisation.** On a wall with two openings, five sections share one check and cannot be told apart. The distance from the corner to the end of the first opening splits them: for two more measurements per storey, errors in chain sections are localised in 99.5 % instead of 96.1 % of cases (all errors: 98.8 instead of 97.4 %, within chance on its own).
3. **Extra diagonals in an L-shape** remove measurements nothing checks (0.65 to 0.14 % of all).
4. **A brace per room** barely changes single errors but separates two errors in one room (86 to 95 %).
5. Measuring plain walls or diagonals twice costs more and brings less.

Differences below about 1.5 percentage points between protocols are within chance (1000 cases each).

## Where it breaks

Same 200 storeys, `linked`, clean measurements unless noted:

| Reality | Room RMS | Storey RMS | False alarms per 100 |
|---|---|---|---|
| Every instrument at 3 mm | 2.2 | 6.8 | 0.13 |
| Scatter 1.5 times the assumed | 3.1 | 7.6 | **3.3** |
| Walls bulge 5 mm (1 σ) at the openings | 2.2 | 11.7 | **1.5** |
| Walls bulge 10 mm | 2.8 | 27.3 | **9.0** |
| Walls bulge 10 mm and the solver is told so (60 storeys) | 2.2 | 29.1 | 0.99 |

- **Bulging walls are the real limit for an old house.** Loosening the straight-wall assumption stops most false alarms, but localisation falls to 85.7 % (below target) and the storey stays at about 30 mm. Rooms remain good; their links do not. Measuring the bulge at the openings should fix this but has not been tested.
- **A room with one door and no window** hangs on an 800 mm base: storey error 25 mm RMS, up to 65 mm (only 6 such rooms). With a window or a second door it is 5 to 7 mm.
- **Outside lengths are weakly checked**; small errors there are the ones most often missed.
- Not covered: heights, wall lean, curved outside walls, outside walls without a window (the prototype rejected them, the present solver does not), more than one storey.

## What the plan must change

1. survey-workflow.md sections 3 and 9: thickness at **both** edges of every opening; at every door both crosswise distances. Required from level 1, otherwise storeys are not determined.
2. Section 3: a subtotal on walls with two or more openings; all visible diagonals in rooms with more than four corners; one brace per room as the control measurement.
3. Section 3: `offset` of the opening edges from the taut string moves from level 2 to level 1 wherever a wall bulges more than about 3 mm. Test this on the synthetic house before surveying the real one.
4. Section 3: 17 to 21 measurements per room, 26 with links, not 12 to 15.
5. Section 8: report suspects with equal evidence as a group ("one of these three"), not as a ranking. Estimate the real scatter from the residuals first; an assumed 3 mm that is really 4.5 mm triples the allowed false alarms.
6. The expectation for a whole storey, "±10 to 20 mm" can become "about ±10 mm (p95) for straight walls, about 50 mm for walls that bulge by 10 mm without being measured".

All six points are applied since.

## Little time, furnished rooms: what each profile buys

Measured 2026-12-23 with the present solver (`solve`) in GitHub Actions: 200 houses per line (seeds 0 to 199), 5 wrong values per house, one at a time. Houses as above, but the outside walls may lack windows. The solver was developed on seeds from 10000 and not changed after the run. The houses follow the same rules as those of the first part but are other houses. No profile has values for heights; they do not influence the plan.

| Profile | Contents |
|---|---|
| `minimal` | room sides, one thickness per door |
| `minimal+placed` | plus one distance along the wall and the width of each opening |
| `minimal+doors` | plus the full set at every door |
| `normal` | plus the diagonals that are free |
| `full` | plus every visible diagonal, subtotals, one brace per room and the outside lengths |
| `full+bows` | plus the gap to a string at every opening edge |

Millimetres; "drawing" and "3D view" = share of rooms or storeys the tool calls good enough for it.

**Empty house, straight walls, no plan**

| Profile | Values per storey | Room RMS | Storey RMS / p95 | "Drawing" room / storey | Storey good for 3D view or better | Wrong value named |
|---|---|---|---|---|---|---|
| `minimal` | 32 | 26.3 | 126.3 / 165.7 | 0 / 0 % | 0 % | 0.1 % |
| `minimal+placed` | 71 | 24.7 | 42.9 / 78.7 | 0 / 0 % | 93.5 % | 0 % |
| `minimal+doors` | 137 | 13.9 | 22.2 / 45.6 | 0 / 0 % | 100 % | 88.4 % |
| `normal` | 151 | 2.1 | 7.5 / 14.4 | 100 / 88.5 % | 100 % | 96.3 % |
| `full` | 165 | 2 | 5 / 9.4 | 100 / 98.5 % | 100 % | 98.8 % |
| `full+bows` | 211 | 2 | 5.3 / 9.9 | 100 / 98.5 % | 100 % | 99.8 % |

**Lived-in house: about 100 mm wrong plan, furniture in front of walls and corners, walls bulging by 5 mm**

| Profile | Values per storey | Room RMS | Storey RMS / p95 | "Drawing" room / storey | Storey good for 3D view or better | Wrong value named |
|---|---|---|---|---|---|---|
| `minimal` | 29 | 34.5 | 55.1 / 96.3 | 0 / 0 % | 98.5 % | 0 % |
| `minimal+placed` | 69 | 34.4 | 48.4 / 87.7 | 0 / 0 % | 100 % | 0 % |
| `minimal+doors` | 135 | 20.5 | 30 / 59.7 | 0 / 0 % | 100 % | 82.5 % |
| `normal` | 142 | 10 | 17.6 / 35 | 67.3 / 19.5 % | 100 % | 83.4 % |
| `full` | 152 | 6 | 10.6 / 19.6 | 82.4 / 68 % | 100 % | 91.5 % |
| `full+bows` | 197 | 4.7 | 7.6 / 13.2 | 90.2 / 86.5 % | 100 % | 97.4 % |

**The same with walls bulging by 10 mm**

| Profile | Values per storey | Room RMS | Storey RMS / p95 | "Drawing" room / storey | Storey good for 3D view or better | Wrong value named |
|---|---|---|---|---|---|---|
| `minimal` | 29 | 34.5 | 55.1 / 96.4 | 0 / 0 % | 98 % | 0 % |
| `minimal+placed` | 69 | 35 | 49.4 / 88.7 | 0 / 0 % | 99.5 % | 0 % |
| `minimal+doors` | 135 | 25.9 | 37.8 / 72.2 | 0 / 0 % | 100 % | 76.9 % |
| `normal` | 142 | 13.2 | 24.2 / 47.5 | 66.7 / 3 % | 100 % | 79.1 % |
| `full` | 152 | 8.1 | 15.8 / 29.7 | 78.4 / 25 % | 100 % | 85.9 % |
| `full+bows` | 197 | 4.7 | 7.6 / 13 | 90.4 / 86 % | 100 % | 97.4 % |

**One thing wrong at a time, empty house, no plan**

| Reality | Profile | Room RMS | Storey RMS / p95 | "Drawing" room / storey | Wrong value named | False requests to re-check per 100 |
|---|---|---|---|---|---|---|
| walls bulge 5 mm (1 σ) | `normal` | 2.2 | 11.6 / 22.5 | 100 / 58 % | 95 % | 0.13 |
| walls bulge 5 mm (1 σ) | `full` | 2 | 7.8 / 15.1 | 100 / 91.5 % | 97.2 % | 0.14 |
| walls bulge 5 mm (1 σ) | `full+bows` | 2 | 5.3 / 9.9 | 100 / 99 % | 99.7 % | 0.11 |
| walls bulge 10 mm | `normal` | 2.2 | 18.6 / 36.1 | 100 / 13.5 % | 90.4 % | 0.13 |
| walls bulge 10 mm | `full` | 2.1 | 12.6 / 24.4 | 100 / 54 % | 95.2 % | 0.18 |
| walls bulge 10 mm | `full+bows` | 2 | 5.3 / 9.8 | 100 / 98.5 % | 99.5 % | 0.12 |
| readings scatter 1.5 times the assumed | `normal` | 3.2 | 9.3 / 17.8 | 100 / 78.5 % | 96.5 % | 0.22 |
| readings scatter 1.5 times the assumed | `full` | 2.9 | 6.7 / 12.3 | 100 / 97.5 % | 98.3 % | 0.3 |
| readings scatter 1.5 times the assumed | `full+bows` | 2.9 | 7.8 / 14.7 | 100 / 98.5 % | 99.2 % | 0.2 |

- **The grades keep their promise.** The worst distance was within twice the limit in 98.8 to 100 % of the cases called "drawing" and 100 % of those called "3D view".
- **Hardly any false alarms:** at most 0.05 false contradictions and 0.3 false requests to re-check per 100 values, over all conditions. The prototype raised 9 with bulging walls.
- **The bulge measure helps where walls bulge.** With 10 mm the storey error falls from 12.6 to 5.3 mm, in the lived-in house from 15.8 to 7.6 mm. In straight houses it buys nothing. So the sheet always has the fields (priority 3) and moves them up when the residuals show that walls leave the straight line by more than 5 mm.
- **A lived-in house rarely becomes a drawing with `normal`:** half of its diagonals are blocked, and 19.5 % of the storeys are good enough, with 10 mm bulge 3 %. All other storeys are still good enough for a 3D view.

**Following the advice.** From the sides on, ten values at a time, 40 houses (seeds 0 to 39) with a plan and 5 mm bulge, storey RMS in mm:

| Values added | 0 | 10 | 20 | 30 | 40 | 50 | 60 | 70 | 80 | 90 | 100 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| as `nosquare status` advises | 52 | 46.3 | 42.9 | 40.9 | 38.1 | 33 | 27.4 | 20.9 | 17 | 11 | 9.9 |
| in random order | 52 | 50.8 | 49.1 | 46.5 | 43.4 | 40.5 | 37.8 | 31 | 26.9 | 20.5 | 15.6 |

### Is the uncertainty honest?

Mostly yes. The benchmark counts how often the *worst* distance between two corners is within twice the largest predicted sigma: 79.9 to 94.1 %. An earlier version of this report called 95 % right for that number, which is wrong: the worst of up to 325 distances leaves 2 σ more often than a single one.

Counted for every single distance (40 development houses, seeds from 10000), 91 to 98.5 % are within 2 σ, where 95 % is right. Exceptions:

- 86 % within a room when the readings scatter 1.5 times more than assumed and only sides are measured. Nothing is measured twice there, so nobody can notice.
- 91 % over the storey in the lived-in house with `minimal+doors`.

What changed for this: errors of a drawing are now related over about 1 m (see [architecture](../architecture.md)). On 40 development houses the worst distance is within 2 σ in 83 instead of 76 % (`minimal+doors`, lived-in) and 89 instead of 85 % (`minimal+placed`).

### Half-measured doors

The first solver put 3 of 264 half-measured states 100 to 230 mm wrong. Cause: a brace that meets the wall almost squarely was used to place the door along the wall, although an edge had been measured there. The present solver uses the measured edge. In 2160 random states of 60 development houses, 6 had a storey error above 75 mm with the old rule, none with the new one.

### Limits

- **Sides alone cannot reveal a wrong value.** Nothing checks them; the tool then says 3D view or sketch, never drawing.
- With `minimal+doors` in a lived-in house about one wrong value in six stays unnamed.
- Not covered: heights, wall lean, more than one storey, a real house.

## Reproduce

```sh
go run ./internal/cmd/benchmark -conditions lived-in -houses 200     # about 3 min on 4 cores
go run ./internal/cmd/benchmark -advice -houses 40                   # below 1 min
```

The workflow `benchmark` in GitHub Actions runs all conditions in parallel. A manual start needs the file on the default branch.

The first part was measured with a prototype that is not part of this repository; its figures cannot be repeated with the present program. Everything from "Little time, furnished rooms" on can be repeated.
