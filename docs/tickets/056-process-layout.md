# 056: Process layout

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 055
- **Spec:** §2, §3.2, §4

## Goal

The repository has `api/`, `agent/`, `memory/` and `shared/`, one Go module at the root, and three process mains.

## Scope

- Move code into the layout in spec §4. `backend/` goes away.
- `api` serves HTTP, plan execution and Core workers. `agent` runs the agent queue. `memory` serves MCP and embedding workers.
- Agent implements `LoadThread` and `StoreRound` with shared plan and capture code and `store`.
- Both `api` and `agent` run a tool catalogue. Agent gets only a `Reader`.
- Local secrets load from `.env` at the repository root.

## Out of scope

Memory HTTP (057). Deploy and CI (058).

## Acceptance criteria

- [x] `go test ./...` from the repository root passes.
- [x] Each process starts from its own directory.
- [x] A capture still reaches the agent and capture detail still renders.

## Notes

Process directories are `package main`. Handlers live in `api/server` and the loop lives in `agent/loop`. River clients set `SkipUnknownJobCheck` so a process can insert a job another process works. Agent jobs use the `agent` queue. Embedding jobs use the `embed` queue so the api and memory processes do not steal each other's default-queue work.
