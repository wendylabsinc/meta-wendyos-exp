# Wendy developer tools

This directory contains the developer-facing tooling written in Go:

- `wendy` – the desktop CLI that helps you build, flash, and manage WendyOS devices.
- `wendy-agent` – the gRPC management service that runs on WendyOS and controls container workloads.
- `api` – shared request/response definitions used by both binaries.

The Go workspace (`go.work`) spans the three modules. You can build everything locally with:

```bash
cd tools
go work sync        # optional, makes GOPATH aware of the modules
go build ./wendy/...
go build ./wendy-agent/...
```

The `wendy-agent` module also includes a reference `Dockerfile` for producing a container image that packages the agent binary. The Yocto recipe `meta-wendyos/recipes-core/wendy-agent/wendy-agent.bb` installs the agent binary and a systemd unit that launches it inside an Alpine-based container with `nerdctl`.

Generated artifacts from Yocto land in `out/`. The `wendy os install` command uses Bubble Tea to guide you through building an image (via `make build DEVICE=...`) and writing it to an external drive.
