# yotocli

## Project Purpose

A fork of `anitschke/yotocli`, a Go command-line tool for managing Yoto players, cards and playlists (`yoto create`, `ls`, `mv`, `add`, uploads, a TUI). The fork carries local patches: file-name titles drop their leading order number, and `yoto create --icon` sets one icon on every track it adds. It is built on the Mac (`make build`) and used by `media-tools`.

## Exceptions to global rules

A fork: `AGENTS.md`, `CONTRIBUTING.md`, the license and most code are upstream's. Local patches land on `main`. Not a server app: no onepage deployment.
