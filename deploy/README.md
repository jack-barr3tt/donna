# VPS deployment

The api, agent and memory processes, the web app, the JavaScript MCP server, Postgres and RustFS run on the VPS. The three Go processes share the `donna` image and start as separate Compose services. `donna-web` serves the SPA and proxies `/api` to `donna-api`. The home GPU server stays on the Tailscale tailnet. Integration services such as Vikunja, Google Calendar, a notes MCP server and a web MCP server are hosted separately. External MCP servers are added from Settings. Host names, domains, paths and secrets stay on the host or in Woodpecker; this runbook uses placeholders only.

Local development uses the repository root `compose.yaml` and [`DEV.md`](../DEV.md), not this stack.

## Manual steps

These need your accounts, DNS and the VPS. The rest of this file is the procedure.

1. Point DNS for `donna.example.com` at the VPS.
2. Give the machine a public TLS reverse proxy and Tailscale.
3. Create Woodpecker tag secrets `deploy_ssh_key`, `deploy_host`, `deploy_user` and `deploy_path` (see [Release secrets](#release-secrets)).
4. Confirm the phase 1 exit test on the deployed web app: a capture appears in the inbox.

## Host prerequisites

On the VPS, install:

- Docker Engine and the Compose plugin
- Tailscale, logged into the same tailnet as the home server
- A reverse proxy that terminates TLS (Caddy, nginx, or equivalent)

Open only 80 and 443 to the internet. Postgres, RustFS, the JavaScript MCP server, the memory MCP server and the api process stay on the Compose network and do not bind host ports.

`deploy_user` must be able to run Docker and write `deploy_path`. `DONNA_PORT` (default `8080`) must be free on localhost for the reverse proxy.

## Host layout

`deploy_path` is a directory on the VPS, for example `/opt/donna`. After the first CI deploy it contains `docker-compose.yml`, `deploy.sh` and `.env.example`. You add the host-only files:

```text
/opt/donna/
  docker-compose.yml
  deploy.sh
  .env                 # copy of .env.example, filled in
  config.yaml          # copy of config.example.yaml, edited
```

The Go containers run as uid 1000, so `config.yaml` and `.env` must be readable by that user (`chmod 644` is enough if the files are not secret from other local users; otherwise `chown 1000` and `chmod 600`).

## Postgres

Compose runs `pgvector/pgvector:pg17`. It creates the `donna` user and database from `POSTGRES_PASSWORD` on first start. Use the same password in `DATABASE_URL`.

```bash
openssl rand -base64 24
```

Donna's first migration runs `CREATE EXTENSION IF NOT EXISTS vector`. The data lives in the `postgres-data` volume.

## RustFS

Generate production keys. Do not reuse the local `donna` / `donna-local-secret` values.

```bash
openssl rand -hex 16   # access key: letters and digits only, no '/'
openssl rand -base64 24
```

Put the same pair in `/opt/donna/.env` as `RUSTFS_ACCESS_KEY` and `RUSTFS_SECRET_KEY`, and as `STORAGE_ACCESS_KEY` and `STORAGE_SECRET_KEY`.

Donna creates the `donna` bucket on startup if it is missing. The RustFS console is not published on the host.

## Donna configuration

Copy [`config.example.yaml`](../config.example.yaml) to `/opt/donna/config.yaml`.

- `server.listen`: `:8080`
- `server.public_url`: the public HTTPS origin of this Donna install, used as the OAuth redirect origin and Client ID Metadata Document. Clients call `{public_url}/api`.
- `storage.endpoint`: `http://127.0.0.1:9000` (Compose overrides this to `http://rustfs:9000`)
- `js.url`: Compose sets `DONNA_JS_URL=http://js-mcp:8091/mcp`
- `memory.url`: Compose sets `DONNA_MEMORY_URL=http://donna-memory:8092/mcp`
- `memory.listen`: Compose sets `DONNA_MEMORY_LISTEN=:8092`
- `followups.url`: Compose sets `DONNA_FOLLOWUPS_URL=http://donna-api:8093/mcp`
- `followups.listen`: Compose sets `DONNA_FOLLOWUPS_LISTEN=:8093`
- `storage.bucket`: `donna`
- Chat and embedding URLs, keys, models and vision are set in the web Settings screen. Until Settings is saved, Donna uses the built-in self-hosted URLs. `inference.llm.timeout` and `inference.embedding.dimensions` are in `config.yaml`.
- External MCP servers are added from Settings after login. Public HTTPS and tailnet names both work. A service published on this VPS is `host.docker.internal`, not `127.0.0.1`.

Copy [`deploy/.env.example`](.env.example) to `/opt/donna/.env`. Production does not set `DONNA_DEV_ACCOUNT`. Leave `REGISTRY=ghcr.io/jack-barr3tt` and `IMAGE_TAG=latest` for the first start. Set `POSTGRES_PASSWORD` to the same password as in `DATABASE_URL`, the production RustFS keys, and:

```bash
DATABASE_URL=postgres://donna:replace-with-the-postgres-password@postgres:5432/donna?sslmode=disable
ENCRYPTION_KEY=replace-with-32-byte-hex-from-openssl-rand
DONNA_JWT_SECRET=replace-with-32-byte-hex-from-openssl-rand
STORAGE_ACCESS_KEY=the-production-access-key
STORAGE_SECRET_KEY=the-production-secret-key
```

If `8080` is already taken, set `DONNA_PORT` to a free localhost port and point nginx at that port. A tag deploy writes the released version into `IMAGE_TAG`.

`config.yaml` and `.env` stay on the host.

## Reverse proxy

Terminate TLS and proxy to localhost. Example Caddyfile:

```caddy
donna.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

If `DONNA_PORT` is not `8080`, proxy to that port instead. `donna-web` serves the SPA and proxies `/api` to the api process.

Do not proxy Postgres, RustFS, the JavaScript MCP server, the memory MCP server or the api process.

## First deploy

On the VPS:

```bash
sudo mkdir -p /opt/donna
sudo chown "$USER" /opt/donna
# copy config.yaml and .env into place as above
```

From a clone of this repository, or after CI has copied the compose files:

```bash
cd /opt/donna
docker login ghcr.io   # if the package is private
./deploy.sh
```

`deploy.sh` pulls the images, starts Postgres and RustFS, runs migrations with the new `donna` image, then starts the stack. If a migration fails, the previous containers stay up.

Check:

```bash
curl -sS http://127.0.0.1:${DONNA_PORT:-8080}/api/health
# {"status":"ok","database":"ok"}
curl -sS https://donna.example.com/api/health
```

A tag on `main` also deploys: Woodpecker SSHs to `deploy_host` as `deploy_user`, copies the compose file and `deploy.sh` into `deploy_path`, and runs `deploy.sh` with that tag's image.

Until the first tag exists, build on a machine with the repository and copy the images, or run `docker compose build` from a checkout whose `deploy/` directory has `config.yaml` and `.env`.

## Account login

The first visit creates the one account. Later visits log in. The browser keeps the refresh token; there is no device API key to paste.

## Web app

Open `https://donna.example.com`. The browser uses the page origin. After login, capture and inbox work without pasting a key.

Create a text capture and confirm it appears in the inbox.

## Release secrets

Woodpecker secrets, limited to the `tag` event on the main repository:

| Secret | Purpose |
| --- | --- |
| `registry_user` | GHCR user (already used to publish) |
| `registry_token` | GHCR token (already used to publish) |
| `github_token` | GitHub Releases |
| `deploy_ssh_key` | Private key whose public half is in `deploy_user`'s `authorized_keys` |
| `deploy_host` | VPS hostname or tailnet name |
| `deploy_user` | SSH user |
| `deploy_path` | Directory that holds the compose file, for example `/opt/donna` |

Fork pull requests do not receive these secrets.

## Logs and restarts

```bash
cd /opt/donna
docker compose logs -f donna-web donna-api donna-agent donna-memory
docker compose ps
```
