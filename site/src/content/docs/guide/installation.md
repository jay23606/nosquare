---
title: Installation
description: Install the command line tool, one file without dependencies.
---

Nosquare is one program file for Linux, macOS and Windows.

## Download

From the first release on, archives for every system are on the [releases page](https://github.com/layer87-labs/nosquare/releases). Unpack one and put `nosquare` into a folder of your `PATH`. Each release has checksums and a signed provenance:

```sh
gh attestation verify nosquare_*.tar.gz --repo layer87-labs/nosquare
```

macOS and Windows warn about a program from the internet that is not signed by a registered developer. The files are not signed that way.

## Build it with Go

Until then, or if you prefer: [Go](https://go.dev/dl/) 1.21 or newer fetches the version the program asks for by itself.

```sh
go install github.com/layer87-labs/nosquare/cmd/nosquare@latest
```

Check it:

```sh
nosquare --version
```

`nosquare view` and `nosquare export html` need the 3D viewer inside the program. Build it from a checkout, see below.

## Pin a version

The format of the files can still change. For a building you care about, install a fixed commit and update on purpose:

```sh
go install github.com/layer87-labs/nosquare/cmd/nosquare@<commit>
```

The building says in `nosquare.yaml` which versions it works with. Another version refuses to touch it.

## The viewer

Downloads contain it: `nosquare view my-house` opens it in your browser. Or use the [viewer on this site](../../viewer/) and drop your `derived/geometry.json` onto it, or build your own copy: see the [viewer component](../../reference/viewer/).

## Work on the program

```sh
git clone https://github.com/layer87-labs/nosquare
cd nosquare
npm --prefix viewer ci && npm --prefix viewer run build
go build -tags viewer ./cmd/nosquare     # without the tag everything but the 3D view works
go test ./...
```
