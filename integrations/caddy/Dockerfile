FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git

WORKDIR /build

# Copy caddy plugin source
COPY . /build/plugin

# Install xcaddy
RUN go install github.com/caddyserver/xcaddy/cmd/xcaddy@latest

# Build against the published acmehub-sdk module, not a local Go workspace.
ENV GOWORK=off

# Build the Caddy version selected by go.mod with the acmehub plugin.
RUN CADDY_VERSION="$(cd /build/plugin && go list -m -f '{{.Version}}' github.com/caddyserver/caddy/v2)" && \
    CGO_ENABLED=0 xcaddy build "$CADDY_VERSION" \
    --with github.com/geektr-cloud/acme-hub/integrations/caddy=/build/plugin

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /build/caddy /usr/bin/caddy

EXPOSE 80 443 2019

ENTRYPOINT ["/usr/bin/caddy"]
CMD ["run", "--config", "/etc/caddy/Caddyfile"]
