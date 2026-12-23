# Website

Astro Starlight, static files, no request to another host. Search works offline (Pagefind).

```sh
# Go has to be installed: the site builds and runs the program (or set NOSQUARE to it)
cd viewer && npm ci && npm run build            # the 3D view
cd ../site && npm ci && npm run build           # writes dist/, checks links and page weight
npm run preview                                 # http://127.0.0.1:4347/nosquare/
npm run e2e                                     # needs a build and `npx playwright install --only-shell chromium`
```

| What | Where it comes from |
|---|---|
| Guide, demo pages | written here, `src/content/docs` |
| Data model, geometry format, survey method, accuracy study, viewer reference | `docs/*.md` and `viewer/README.md`, copied by `scripts/content.mjs` on every build. Edit them there |
| Command line reference, output shown in the guide, sample sheet (PDF) | the program itself, run by `scripts/generate.mjs`. A guide step that stops working fails the build |
| "Try this" links | `src/demos.ts`, also used by the tests |
| Pictures | `npm run shots` after a change of the viewer or the examples, then commit |
| Picture of the sample sheet | page 2 of `public/measuring-sheet.pdf`, `pdftoppm -r 144`, saved as `src/assets/measuring-sheet.webp` |
| Drawings that pages link to | `public/sheets`, drawn on every build |
| Pictures of a floor plan and a room sheet | `nosquare draw --format pdf`, `pdftoppm -r 110`, 1600 px wide, saved as `src/assets/floor-plan.webp` and `room-sheet.webp` |
| Diagrams | `node scripts/diagrams.mjs` when the build says that one has changed |

Publishing: the workflow `site` builds and tests every pull request. It publishes to GitHub Pages only when started by hand on `main`.
