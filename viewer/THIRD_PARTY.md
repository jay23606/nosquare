# Third-party code in the built viewer

| Package | Version | Licence | Use |
|---|---|---|---|
| [three.js](https://github.com/mrdoob/three.js) | 0.187.0 | MIT, © 2010-2026 three.js authors | WebGL rendering, orbit controls, triangulation (contains [earcut](https://github.com/mapbox/earcut), ISC, © Mapbox) |

The full texts are in [licenses](licenses). The build puts them into every file it writes, so an exported page carries them too.

Everything else, icons included, is written for this repository. Build and test tools (Vite, TypeScript, Vitest, Playwright) are not part of the output.
