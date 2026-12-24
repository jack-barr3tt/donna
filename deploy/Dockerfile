# Production image: api, agent and memory binaries, goose, migrations and the built web app.
# Build from the repository root:
#   docker build -f deploy/Dockerfile .
# Compose starts each process with: api | agent | memory

FROM node:22-bookworm AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
COPY api/openapi.yaml /src/api/openapi.yaml
RUN npm run build

FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY generate.go ./
COPY api/ ./api/
COPY agent/ ./agent/
COPY memory/ ./memory/
COPY shared/ ./shared/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/donna-api ./api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/donna-agent ./agent
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/donna-memory ./memory
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goose github.com/pressly/goose/v3/cmd/goose

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget \
	&& adduser -D -H -u 1000 donna
COPY --from=build /out/donna-api /usr/local/bin/donna-api
COPY --from=build /out/donna-agent /usr/local/bin/donna-agent
COPY --from=build /out/donna-memory /usr/local/bin/donna-memory
COPY --from=build /out/goose /usr/local/bin/goose
COPY database/migrations /app/database/migrations
COPY --from=web /src/web/dist /app/web/dist
COPY deploy/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 755 /usr/local/bin/entrypoint.sh /usr/local/bin/donna-api /usr/local/bin/donna-agent /usr/local/bin/donna-memory /usr/local/bin/goose \
	&& chown -R donna:donna /app

USER donna
WORKDIR /app
ENV DONNA_CONFIG=/config/config.yaml \
	DONNA_MIGRATIONS_DIR=/app/database/migrations \
	DONNA_WEB_DIST=/app/web/dist
EXPOSE 8080 8092
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
CMD ["api"]
