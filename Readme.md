# Lighthouse

Lighthouse is a backend built as a small set of independent services. Right now it has two: a **gateway** that takes HTTP requests from the outside world, and an **identity** service that manages organizations.

---

## How it works

Most backends are one big program. Lighthouse splits that into smaller services, each with its own job. The idea is that each service can be developed, tested, and scaled on its own.

Here is how a request travels through the system:

```
Client (curl, browser, app)
        |
        | HTTP + JSON
        v
   Gateway :8080          <-- the only thing the outside world talks to
        |
        | ConnectRPC (HTTP/2 + Protobuf)
        v
  Identity :8081          <-- owns organizations, users, and permissions
        |
        v
    Postgres
```

**Gateway** speaks plain HTTP and JSON. That is what clients, browsers, and tools like curl understand. Internally it translates those requests into RPC calls to the other services.

**Identity** never talks to the outside world directly. It only answers calls from the gateway (or other internal services). It stores everything in its own Postgres database.

---

## What is RPC?

RPC stands for Remote Procedure Call. Instead of calling a function in the same program, you call a function that runs in a different service, possibly on a different machine.

Lighthouse uses **ConnectRPC** as its RPC framework. ConnectRPC uses HTTP/2 under the hood, and sends data as **Protobuf** (a compact binary format) instead of JSON. This makes service-to-service calls fast and type-safe.

---

## What is Protobuf?

Protobuf (Protocol Buffers) is a language for describing data and APIs. You write a `.proto` file that describes what a service can do and what its messages look like, and then a tool generates Go code from it.

The proto file for the identity service lives at `proto/lighthouse/identity/v1/organizations.proto`. The generated Go code goes into `gen/`. You should never edit the files in `gen/` by hand.

---

## Project structure

```
proto/          API contracts written in Protobuf (.proto files)
gen/            Go code generated from the proto files (do not edit)
cmd/
  gateway/      main.go for the gateway service
  identity/     main.go for the identity service
internal/
  gateway/      HTTP handlers that translate REST to RPC calls
  identity/     business logic and in-memory store for organizations
  platform/
    config/     reads config from environment variables
    logs/       structured JSON logging
    postgres/   opens and health-checks the Postgres connection
    rpc/        shared RPC helpers (request IDs, interceptors, clients)
deploy/
  postgres/     SQL that runs once to create databases on first start
api/
  gateway.http  HTTP request examples you can run from your editor
```

---

## Prerequisites

You need the following tools installed before you can run or build Lighthouse.

### Go

Install Go 1.24 or later from https://go.dev/doc/install.

### buf

`buf` is a tool that lints and generates Go code from `.proto` files.

```bash
brew install bufbuild/buf/buf
```

Verify it works: `buf --version`

### protoc-gen-go

Generates Go structs from proto messages.

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
```

### protoc-gen-connect-go

Generates ConnectRPC client and server interfaces from proto files.

```bash
go install connectrpc.com/connect/cmd/protoc-gen-connect-go@latest
```

### Add Go tools to your PATH

The tools above are installed into your Go bin directory. You need that directory on your `PATH` so your shell can find them.

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

Add that line to your `~/.zshrc` or `~/.bashrc` so it stays after a restart.

### Docker

Docker is used to run Postgres locally. Install Docker Desktop from https://www.docker.com/products/docker-desktop.

---

## Running locally

Start Postgres with Docker Compose. This creates the database and waits until it is ready.

```bash
make up
```

In a separate terminal, start the identity service:

```bash
make run-identity
```

In another terminal, start the gateway:

```bash
make run-gateway
```

The gateway is now listening at `http://localhost:8080`.

To stop Postgres and remove its data:

```bash
make down
```

---

## Trying the API

The file `api/gateway.http` has ready-to-run examples. If you use VS Code, install the **REST Client** extension and click "Send Request" above each block.

You can also use curl:

**Create an organization:**

```bash
curl -s -X POST http://localhost:8080/v1/organizations \
  -H "Content-Type: application/json" \
  -d '{"name": "Acme Inc", "slug": "acme"}' | jq
```

**Get it back** (replace the ID with the one you got above):

```bash
curl -s http://localhost:8080/v1/organizations/<id> | jq
```

**Check if the gateway is ready:**

```bash
curl -s http://localhost:8080/readyz | jq
```

An organization has three fields:
- `name` is a human-readable label, up to 100 characters.
- `slug` is used in URLs: lowercase letters and digits only, joined by single dashes (like `acme` or `acme-eu-2`), between 3 and 40 characters.
- `id` is a UUID assigned by the server.

---

## Running the tests

```bash
make test
```

To catch data race bugs (two goroutines writing the same variable at the same time):

```bash
make test-race
```

---

## Regenerating code from proto files

If you change a `.proto` file, run this to update the generated Go code:

```bash
make proto
```

This runs `buf lint` first to catch mistakes in the proto file, then `buf generate` to write the new Go code into `gen/`.

To check that your changes do not break existing clients (no fields removed, no types changed):

```bash
buf breaking --against '.git#branch=main'
```

---

## Environment variables

Each service reads its config from environment variables on startup. On a laptop, everything has a sensible default so you do not need to set anything. In production, you must set at least `DATABASE_URL`.

| Variable           | Default (dev)                               | Description                        |
|--------------------|---------------------------------------------|------------------------------------|
| `lighthouse_ENV`   | `dev`                                       | Set to `prod` in production        |
| `HTTP_ADDR`        | `:8081` (identity) / `:8080` (gateway)      | Address the service listens on     |
| `DATABASE_URL`     | `postgres://localhost:5432/<service>`       | Postgres connection string         |
| `IDENTITY_URL`     | `http://localhost:8081`                     | Where the gateway finds identity   |
| `LOG_LEVEL`        | `info`                                      | One of `debug`, `info`, `warn`, `error` |
| `SHUTDOWN_TIMEOUT` | `10s`                                       | How long to wait for requests to finish on shutdown |

---

## Adding a new service

The pattern for a new service follows what `identity` already does:

1. Write a `.proto` file in `proto/lighthouse/<service>/v1/`.
2. Run `make proto` to generate the Go interfaces.
3. Create `internal/<service>/handler.go` and implement the interface.
4. Create `cmd/<service>/main.go` using `config.Load`, `server.New`, and `srv.Handle`.
5. Add the service to `docker-compose.yml` if it needs a database.
