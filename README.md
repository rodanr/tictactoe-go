# Tic-Tac-Toe

A TCP Tic-Tac-Toe server and terminal client in Go.

## Usage

Start the server:

```sh
go run ./cmd/server
```

Open two terminals for the players:

```sh
go run ./cmd/client -name alice
go run ./cmd/client -name bob
```

Type a cell number (`1-9`) on your turn, or `q` to quit.

Build binaries:

```sh
go build -o bin/server ./cmd/server
go build -o bin/client ./cmd/client
```

Run tests:

```sh
go test -race ./...
```

## Configuration

Server flags:
- `-addr` (default `:8080`)
- `-admin-addr` (default `localhost:8081`, serves `/healthz` and `/debug/vars`)
- `-max-connections` (default `1000`)
- `-turn-timeout` (default `60s`)
- `-log-json` (default `false`)
- `-log-level` (default `info`)

Client flags:
- `-addr` (default `localhost:8080`)
- `-name` (optional)

## Protocol

Messages are newline-delimited JSON (max 4 KiB per line), testable directly with `nc localhost 8080`:

```json
{"type":"join","name":"alice"}
{"type":"move","cell":5}
```

The server responds with `joined`, `start`, `state`, `end`, or `error` messages.

## How it works

Raw TCP with JSON lines is used instead of HTTP or gRPC to keep framing minimal and avoid third-party dependencies.

Players are paired in arrival order, and each match runs in its own goroutine that owns the board and turn timer so no mutex is needed around game state. Invalid moves return an error without resetting the turn clock. On `SIGINT` or `SIGTERM`, `/healthz` returns `503`, the listener closes, connected players get a shutdown message, and the server waits for active goroutines to exit. All state is kept in memory for a single server instance.
