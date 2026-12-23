# Production image: Go binary, goose, migrations and the built web app.
# Build from the repository root:
#   docker build -f deploy/Dockerfile .

FROM node:22-bookworm AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
COPY backend/openapi.yaml /src/backend/openapi.yaml
RUN npm run build

FROM golang:1.27.4-bookworm AS build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/donna .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goose github.com/pressly/goose/v3/cmd/goose

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget \
	&& adduser -D -H -u 1000 donna
COPY --from=build /out/donna /usr/local/bin/donna
COPY --from=build /out/goose /usr/local/bin/goose
COPY database/migrations /app/database/migrations
COPY --from=web /src/web/dist /app/web/dist
COPY deploy/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 755 /usr/local/bin/entrypoint.sh /usr/local/bin/donna /usr/local/bin/goose \
	&& chown -R donna:donna /app

USER donna
WORKDIR /app
ENV DONNA_CONFIG=/config/config.yaml \
	DONNA_MIGRATIONS_DIR=/app/database/migrations \
	DONNA_WEB_DIST=/app/web/dist
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s --retries=5 \
	CMD wget -q -O /dev/null http://127.0.0.1:8080/health || exit 1
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
