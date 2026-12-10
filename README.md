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

## How it works

Clients communicate over TCP using newline-delimited JSON. Players are paired in arrival order, and each match runs in its own goroutine that owns the board state and turn timer. On `SIGINT` or `SIGTERM`, the server stops accepting new connections, notifies connected players, and drains active games before exiting.
