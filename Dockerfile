FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/frontarr . && mkdir -p /out/data
# Starts as root only to make /data its own, then runs as 65532 (or PUID/PGID).
FROM gcr.io/distroless/static-debian12
COPY --from=build /out/frontarr /frontarr
COPY --from=build --chown=65532:65532 /out/data /data
# A container can't tell which computer is asking, so set it up right after starting it.
ENV DATA_DIR=/data LISTEN=:8788 SETUP_FROM=any
EXPOSE 8788
VOLUME ["/data"]
ENTRYPOINT ["/frontarr"]
