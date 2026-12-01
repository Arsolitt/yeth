 FROM --platform=$BUILDPLATFORM golang:1.27@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5 AS build
 ARG TARGETOS
 ARG TARGETARCH
 ARG VERSION=dev
 WORKDIR /src
 COPY go.mod go.sum ./
 RUN go mod download
 COPY . .
 RUN mkdir -p /out && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/yeth ./cmd/yeth

FROM scratch
ARG VERSION=dev
LABEL org.opencontainers.image.title="yeth" \
      org.opencontainers.image.description="A utility for building dependency graphs between applications and calculating their hashes." \
      org.opencontainers.image.source="https://github.com/Arsolitt/yeth" \
      org.opencontainers.image.licenses="GPL-3.0-only" \
      org.opencontainers.image.version="$VERSION"
COPY --from=build /out/yeth /usr/local/bin/yeth
WORKDIR /workspace
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/yeth"]
