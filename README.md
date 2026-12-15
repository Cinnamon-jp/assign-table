# assign-table

A standalone Go CLI tool that generates printable dormitory room-to-task assignment sheets and task-to-room reverse lookup sheets as a single A4 PDF (`./output.pdf`) from `./input.yaml` and `./history.json`.

See [docs/designs/assign-table.md](docs/designs/assign-table.md) for the full design specification and [docs/OPERATOR_GUIDE_JA.txt](docs/OPERATOR_GUIDE_JA.txt) for Windows operator instructions.

## Quick Start

```bash
cp input.yaml.example input.yaml
go run ./cmd/assign-table validate
go run ./cmd/assign-table generate
```

## Build

Local binary:

```bash
go build -trimpath -ldflags "-s -w -X main.version=dev" -o assign-table ./cmd/assign-table
```

Windows x86_64 static binary (zero CGO, embedded `NotoSerifJP-Bold.ttf`):

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=dev" -o assign-table.exe ./cmd/assign-table
```

## Verification & Tests

Static analysis (host + Windows target):

```bash
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
```

Unit, differential, property, PDF-content, and CLI end-to-end tests:

```bash
go test -race ./...
```

Coverage gate (`internal/...`):

```bash
go test -race -coverprofile=coverage.out -coverpkg=./internal/... ./internal/...
```

Fuzz tests:

```bash
go test -fuzz=^FuzzParseRoomSpec$ -fuzztime=10s ./internal/config
go test -fuzz=^FuzzLoadConfig$ -fuzztime=10s ./internal/config
```

## Version Control

This repository uses `jj` (Jujutsu) for version control (`AGENTS.md`).
