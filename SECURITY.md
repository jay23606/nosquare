# Security

## Report a problem

Please do not open a public issue. Use [private vulnerability reporting](https://github.com/layer87-labs/nosquare/security/advisories/new) on GitHub. Say what an attacker can do, and how to see it: a file, a command or a request is best. Do not send data of a real building.

You get an answer within a week. This is a small project without a bug bounty. We name you in the advisory if you like.

## Versions

Only the latest release gets fixes.

## What counts

| Part | Examples of a problem |
|---|---|
| Reading files | a building, PDF or geometry that makes the program write outside its directory, run something, or use unlimited time or memory |
| Viewer and exported pages | a building that runs script, or a page that sends data anywhere |
| Server | seeing or changing a building without the right to, learning who has an account, stopping the service for others |
| Releases | a download, image or chart that does not match its checksum, signature or provenance |

A wrong dimension is a bug, not a security problem: please open an issue.

## Check a download

Every release has `SHA256SUMS` and a signed provenance that says which commit and workflow built it:

```sh
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify nosquare_*.tar.gz --repo layer87-labs/nosquare
```

`SHA256SUMS` is signed as well (`SHA256SUMS.sigstore.json`, for `cosign verify-blob`). [Running the server](docs/operations.md#image) says how to check the image.
