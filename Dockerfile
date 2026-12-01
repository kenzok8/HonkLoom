FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY . .
ARG VERSION=v0.1.0
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X honkloom/internal/daemon.PanelVersion=${VERSION}" -o /out/honkloom ./cmd/honkloom

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/honkloom /usr/bin/honkloom
EXPOSE 2027
ENTRYPOINT ["/usr/bin/honkloom", "-listen", "0.0.0.0:2027", "-data", "/etc/honkloom", "-config", "/etc/honk/config.dae", "-core", "/usr/bin/honk-core"]
