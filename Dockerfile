# syntax=docker/dockerfile:1
# The CLI as an image: a single static binary at /hk and its licence. Copy it
# into a service image (COPY --from=ghcr.io/hearthkey/hearthkey-cli /hk /usr/local/bin/hk)
# or run it as an init container that exports secrets to a tmpfs volume.
# Cross-compiles on the build platform so multi-arch images need no emulation.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w -X github.com/hearthkey/hearthkey-cli/internal/version.Version=${VERSION} -X github.com/hearthkey/hearthkey-cli/internal/version.Commit=${COMMIT} -X github.com/hearthkey/hearthkey-cli/internal/version.Date=${DATE}" \
    -o /hk .

# Runs as root so an init container can write to a freshly created volume;
# set user: in compose when the target directory allows it.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /src/LICENSE /LICENSE
COPY --from=build /hk /hk
ENTRYPOINT ["/hk"]
