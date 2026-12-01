FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY . .
ARG VERSION=v0.1.0
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X honkloom/internal/daemon.PanelVersion=${VERSION}" -o /out/honkloom ./cmd/honkloom

FROM alpine:3.21 AS bundle
ARG TARGETARCH
WORKDIR /bundle
COPY scripts/bundle.lock.json /tmp/lock.json
RUN apk add --no-cache jq \
	&& core_repo="$(jq -r .core.repo /tmp/lock.json)" core_tag="$(jq -r .core.tag /tmp/lock.json)" \
	&& name="$(jq -r ".core.assets.${TARGETARCH}.name" /tmp/lock.json)" sha="$(jq -r ".core.assets.${TARGETARCH}.sha256" /tmp/lock.json)" \
	&& wget -q -O core.tar.gz "https://github.com/${core_repo}/releases/download/${core_tag}/${name}" \
	&& echo "${sha}  core.tar.gz" | sha256sum -c - \
	&& mkdir core && tar -xzf core.tar.gz -C core --strip-components=1 \
	&& geo_repo="$(jq -r .geo.repo /tmp/lock.json)" geo_tag="$(jq -r .geo.tag /tmp/lock.json)" \
	&& mkdir geo && for f in geoip.dat geosite.dat; do \
		wget -q -O "geo/$f" "https://github.com/${geo_repo}/releases/download/${geo_tag}/$f" \
		&& echo "$(jq -r ".geo.assets[\"$f\"]" /tmp/lock.json)  geo/$f" | sha256sum -c -; \
	done

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/honkloom /usr/bin/honkloom
COPY --from=bundle /bundle/core/honk-core /usr/bin/honk-core
COPY --from=bundle /bundle/core/LICENSE /usr/share/licenses/honk-core/LICENSE
COPY --from=bundle /bundle/geo/ /usr/share/honkloom/geo/
EXPOSE 2027
ENTRYPOINT ["/usr/bin/honkloom", "-listen", "0.0.0.0:2027", "-data", "/etc/honkloom", "-config", "/etc/honk/config.dae", "-core", "/usr/bin/honk-core", "-assets", "/usr/share/honkloom/geo"]
