---
title: What the AI does, what the program does
description: The AI talks and types, the program computes. Why the line is drawn there.
---

Nosquare works without any AI. With one, you do not have to write files.

| The AI | The program |
|---|---|
| reads a photo of a plan and lists rooms, doors and windows | keeps every measurement with date and instrument |
| turns "three metres forty-two" into a value and repeats it to you | computes the geometry and the margin of error |
| reads handwriting on a photographed sheet | finds contradictions and names the suspects |
| asks for the next measurements in plain words | decides which measurement helps most |
| explains what a finding means | draws the sheet and the 3D model |

**The program contains no AI.** The same input gives the same output, byte for byte. A language model that calculates a wall is guessing, and a guess looks just like a result.

## Rules the AI has to follow

They are part of the [skill](https://github.com/layer87-labs/nosquare/blob/main/skill/nosquare/SKILL.md) that comes with the program:

1. Never invent, round or complete a value. No value means nothing is stored.
2. Repeat every value to the person before it is written.
3. Mark an estimate from a photo as estimated, and say so.
4. Never confirm an unusual value on its own.
5. Never report an angle that rests on the plan as if it had been measured.

The program does not rely on good behaviour alone. A value far from the expected one is refused until it is explicitly confirmed, whoever sends it.

## Where your data goes

The program and the viewer run on your computer and send nothing. If you use an AI service, what you show it goes to that service: photos, plans, dictated values. If you do not want that, fill in the PDF and import it. That way needs no AI at all.
