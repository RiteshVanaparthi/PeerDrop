# syntax=docker/dockerfile:1

# Build stage. Base images are pinned by tag and multi-arch index digest.
FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build

WORKDIR /src

# The service currently depends only on the Go standard library, so there is no go.sum.
COPY services/signaling/go.mod ./
COPY services/signaling/ ./

ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w -buildid=" -o /out/server ./cmd/server

# Runtime stage: distroless static image, non-root UID/GID 65532, no shell or package manager.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS runtime

COPY --from=build /out/server /server

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]
