---
title: How accurate is it?
description: The figures from 200 computed test houses, what they mean and when they do not hold.
---

**In short:** in the test, corners within a room came out about 2 mm off on average and rarely more than 4 mm. Across a whole storey it was 5.5 mm, rarely more than 10 mm. This holds for walls that are straight, and only if the [doors are measured properly](../measuring/#measure-at-the-doors).

:::caution[Computed houses, not real ones]
All figures come from 200 invented storeys with simulated measuring errors. None of them has been checked in a real building yet.
:::

## The test

A program made up 200 crooked storeys with six rooms each and "measured" them like a careful layperson: laser good to 3 mm, folding rule good to 2 mm. The solver only saw the measurements. Then its result was compared with the truth.

The figures belong to the version of the solver used in that study. "On average" means the root mean square, "rarely more" means that 95 of 100 corners were better.

| | One wall thickness per door | Both thicknesses and two crosswise distances |
|---|---|---|
| Error within a room | 2.2 mm, rarely more than 3.9 | **2.1 mm, rarely more than 3.8** |
| Error across the storey | 41 mm, rarely more than 82 | **5.5 mm, rarely more than 10** |
| One wrong value: is it among the three suspects? | in 84 of 100 cases | **in 97 of 100 cases** |
| False alarms per 100 correct values | 0.3 | **0.2** |
| Measurements per storey | 126 | 154 |

The worst single corner within a room was 8.9 mm off.

## When it gets worse

| In the house | What happens |
|---|---|
| Walls bulge by 5 mm and nobody measures it | error across the storey about 12 mm |
| Walls bulge by 10 mm and nobody measures it | about 27 mm across the storey |
| Your measurements scatter 1.5 times as much as assumed | rooms stay good (3 mm) |
| A room with one door and no window | that room can be about 25 mm out of place, at worst 65 |

Bulging walls are the real limit in an old house. The rooms themselves stay accurate. How they sit next to each other does not.

## With little time

The program tells you what your survey is good enough for. In an empty house with straight walls, 200 computed storeys:

| You measure | Values per storey | Error across the storey | Good enough for |
|---|---|---|---|
| walls, doors roughly placed | 71 | 44 mm | a 3D view |
| plus everything at the doors | 136 | 24 mm | a 3D view |
| plus the free diagonals | 150 | 8 mm | a drawing, in 82 of 100 storeys |
| plus subtotals and one check per room | 164 | 5 mm | a drawing, in 97 of 100 storeys |

In a furnished house with bulging walls the errors are larger, and a drawing needs more values. Only small samples exist for that so far. If you measure walls only, the program cannot notice a wrong value.

## What was not tested

- heights, sloping floors and leaning walls
- more than one storey
- curved walls
- a real house; furniture was only simulated, on a few storeys

## The figure on each dimension

Every length in the model carries its own margin. "3.420 m ± 0.004 m" is one standard deviation: about two of three such values are that close to the truth, 95 of 100 within twice the margin. In the test, 95.4 of 100 were.

A dimension from an old plan shows a margin of several centimetres. That is not a flaw. It tells you where to measure before you order something.

Setup, all results and pictures are in the [accuracy study](../../reference/accuracy-study/).
