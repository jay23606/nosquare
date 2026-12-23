# The server, the migration job and the admin commands in one image.
# The two build stages are the official images: nothing of them ends up in the result, and Chainguard offers only the newest
# Go and Node without an account, not the version that go.mod asks for.
FROM --platform=$BUILDPLATFORM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS viewer
WORKDIR /src/viewer
COPY viewer/package.json viewer/package-lock.json ./
RUN npm ci --ignore-scripts
COPY viewer/ ./
# the examples of the static demo stay out; types are checked in CI
RUN mkdir ../examples && npx vite build && npx vite build --mode lib

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=viewer /src/viewer/dist ./viewer/dist
ARG TARGETOS TARGETARCH
# timetzdata: the base image below has certificates, but no time zones
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags viewer,timetzdata -trimpath -ldflags "-s -w" -o /nosquare ./cmd/nosquare

FROM cgr.dev/chainguard/static:latest@sha256:9616212efb30553fb3426d2ce6dc82ff0c0199b209052683a76401331b654b80
# the base image labels itself; this image is not from its vendor
LABEL org.opencontainers.image.title="nosquare" org.opencontainers.image.licenses="Apache-2.0" org.opencontainers.image.source="https://github.com/layer87-labs/nosquare" \
  org.opencontainers.image.url="https://github.com/layer87-labs/nosquare" org.opencontainers.image.vendor="" org.opencontainers.image.authors="" org.opencontainers.image.created=""
COPY LICENSE NOTICE internal/licenses/THIRD_PARTY.txt deploy/licenses/BASE_IMAGE.txt /licenses/
COPY --from=build /nosquare /nosquare
# inside a container the port is only reachable from its network; do not publish it
ENV NOSQUARE_OPS_LISTEN=:9090
USER 65532:65532
EXPOSE 8080 9090
ENTRYPOINT ["/nosquare"]
CMD ["serve"]
