# Strategy

Goal: manage Yoto cards and playlists from the command line. A fork carrying two local patches: file-name titles drop
their leading order number, and `yoto create --icon` sets one icon on every track it adds.

How this project should end up (**Planned setup**) and what is actually in place today (**Current setup**). When a
planned item is built, move it down to Current setup; the step's detail goes to `DONE.md`. Open work is in
`NEXT-STEPS.md`.

## Planned setup

The goal, by area. Only where it differs from the current setup; each gap names its step.

Nothing differs from today; open work is in `NEXT-STEPS.md`.

## Current setup

### general
- Upstream YotoCLI v1.x (Go: `cmd/`, `internal/`, `pkg/`) plus the two local patches; see `media-tools` for the upload runbook and the patch lessons.
