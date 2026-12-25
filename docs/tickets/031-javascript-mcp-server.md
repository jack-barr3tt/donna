# 031: JavaScript MCP server

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 022
- **Spec:** §8.5.1, §8.11, §11

## Goal

The agent can run sandboxed JavaScript for computation such as dates, formatting and data handling. Scripts cannot make mutations.

## Scope

- `js-mcp/`: a JavaScript MCP server with two pure tools, `packages` and `run` (`script`), served over streamable HTTP. Always on, trusted. `shared/servers/js/` holds the catalogue registration.
- Scripts import from the packages `packages` lists, currently date-fns and `@date-fns/tz`. No network, filesystem, credentials, environment or host APIs. Time, memory and output limits.
- Local and production Compose both run the server in the `donna-js-mcp` image.

## Out of scope

Other languages.

## Acceptance criteria

- [x] A script returns the date of "next Friday" from a given time and zone, correctly across a clock change.
- [x] The sandbox cannot reach the network, filesystem or environment; an endless loop and a memory hog are stopped.
- [x] A script error is returned as a result the agent can act on.
- [x] A real capture with a relative date produces the right date with the configured model (manual check, recorded in Notes).

## Notes

- The JavaScript MCP server lives in `js-mcp/` (`src/server.ts`, `src/eval.ts`, `src/bundle.ts`, `src/packages.ts`). `npm run build` writes `dist/`. Catalogue registration is in `shared/servers/js/`. The api and agent processes register it with `servers.RegisterOwn` and call `js.url`. Local Compose publishes the container on `127.0.0.1:8091`. Production Compose runs the `donna-js-mcp` image as service `js-mcp` on the Compose network and sets `DONNA_JS_URL=http://js-mcp:8091/mcp`.
- `packages` lists the importable packages. `run` bundles the script with esbuild, then starts a fresh Node evaluator. The script runs in an `isolated-vm` isolate; the child also has the permission model on and environment `TZ=UTC` only. The child may read `/etc/alpine-release` so `isolated-vm` can load on Linux. The `donna-js-mcp` image and `npm test` in `js-mcp/` need Node 24 or later.
- Limits live in `config.yaml` under `js`: `timeout` 2s, `memory_bytes` 128 MiB, `max_output_bytes` 64 KiB.
- `js-mcp` tests start the built server on a free port and call `packages` and `run` over MCP. Local `make dev` uses Docker.
- Manual check on 23 Dec 2026: chat model `gpt-6.1-terra`. Capture "Remind me tomorrow to buy oat milk." at 2026-12-23 09:14 Europe/London. The agent called `js.run` with `TZDate` and `dateFns.addDays`, which returned `Thursday, 24 December 2026`, and finished with "Your reminder is to buy oat milk tomorrow, Thursday 24 December." Capture id `68e18e49-8550-41dd-95a9-cd8243adb31c`.
