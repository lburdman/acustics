# Running and deploying

How to build and run the HTTP server and the frontend it serves, and what the
optional Python validation worker needs. Everything here describes what the code
in `cmd/server`, `internal/api` and `py-worker` does; the repository ships no
Dockerfile, process-manager unit, TLS setup or cloud configuration, and this
document does not invent any.

## Build

Go 1.24+ is the only requirement for the server.

```sh
go build -o bin/server ./cmd/server
```

`make install` builds `bin/server` together with the other commands, and
`make serve` runs `go run ./cmd/server` with the default flags.

The server uses the in-process Go engine (`engine.NewLocal()`); the material
catalog is embedded in the binary. The frontend is **not** embedded — it is read
from a directory at run time (see below).

## Run

```sh
./bin/server                         # API on :8080, frontend from ./web
./bin/server -addr :9090 -web /srv/acustics/web
./bin/server -web ""                 # API only
```

### Flags

| Flag | Default | Meaning |
|---|---|---|
| `-addr` | `":8080"` | Listen address, in the form accepted by Go's `net/http` (`host:port` or `:port`). |
| `-web` | `"web"` | Directory of static frontend files. An empty value disables the frontend. |

There are no other flags, and the server reads no environment variables or
configuration files. The defaults above, written as Go literals (strings in double quotes), are checked against
`cmd/server/main.go` by `cmd/server/deploy_doc_test.go`, so this table cannot
drift from the code.

### Behaviour at start-up and shutdown

- Logs go to stderr as `slog` text: a `listening` line with the address, and one
  `request` line per request (method, path, status, duration).
- The server sets `ReadHeaderTimeout` 5 s, `ReadTimeout` 15 s, `WriteTimeout`
  30 s and `IdleTimeout` 60 s.
- On `SIGINT` or `SIGTERM` it stops accepting connections and gives in-flight
  requests up to 10 s to finish, then exits. If it cannot listen (for example the
  port is taken) it logs `server stopped` and exits with status 1.
- The server speaks plain HTTP. It has no TLS and no authentication; anything
  beyond that must be provided in front of it.

## The frontend

The frontend is the static site in `web/` (`index.html`, `style.css`, `js/`,
`fonts/`, `vendor/`). The same process serves it:

- `/api/…` and `/healthz` go to the API.
- Every other path is served by Go's `http.FileServer` from the `-web` directory,
  so `/` returns `web/index.html`.

The bundled server serves the frontend at `/`, and the frontend sends its API
requests to root-relative paths such as `/api/analyze` and `/api/materials` on
the same origin.

The `-web` value is used as given: a relative path such as the default `web` is
resolved against the server's working directory, so run the binary from the
repository root or pass an absolute path. The directory is checked once at
start-up:

- if it exists, it is served and the log says `serving frontend`;
- if it does not exist, the server logs `no frontend directory; serving the API
  only` and starts anyway, and `/` returns 404;
- if `-web ""`, no frontend is served and nothing is logged about it.

## Is the Python worker required?

**No.** `cmd/server` does not import `internal/oracle` and never starts Python.
The HTTP handlers call the in-process Go engine only, so a deployment needs the
server binary (and, for the UI, the `web/` directory) and nothing else.

The worker is used only by the validation tooling: `cmd/validate` (`make
validate`) and the Go oracle tests call it as a subprocess. When it cannot run,
`cmd/validate` reports check B6 as `NOT RUN` rather than failing it.

## The validation worker

`py-worker/worker.py` reads one JSON request on stdin and writes one JSON
response on stdout; the wire format is in
[`py-worker/CONTRACT.md`](../py-worker/CONTRACT.md).

| Requirement | Needed for |
|---|---|
| `python3` on `PATH` (the Go client runs `python3` by default) | everything |
| `numpy` | `validate.modal` — the independent modal cross-check |
| `pyroomacoustics` | `validate.statistical` — the Sabine/Eyring cross-check; without it that operation returns `ORACLE_UNAVAILABLE` |

```sh
pip install numpy pyroomacoustics
make py-test       # python3 py-worker/test_worker.py
make validate      # go run ./cmd/validate -out VALIDATION_REPORT.md
echo '{"op":"validate.modal","room":{"lx":3.0,"ly":2.7,"lz":2.63},"fMaxHz":300,"speedOfSoundMps":343.0}' \
  | python3 py-worker/worker.py
```

`validate` also accepts `-strict` (exit non-zero when a gating check fails) and
`-out -` (write the report to stdout).

## Smoke-testing a deployment

Replace the host and port with your `-addr`. The routes and their bodies are
specified in [`API.md`](API.md); these calls only confirm the process is up and
wired correctly.

```sh
# Liveness: {"status":"ok"}
curl -fsS http://localhost:8080/healthz

# The embedded absorption catalog (GET, no parameters)
curl -fsS http://localhost:8080/api/materials

# One mode of the reference room, as a 16x16 grid
curl -fsS 'http://localhost:8080/api/mode-field?nx=1&ny=0&nz=0&gridW=16&gridH=16'

# The frontend, when -web points at an existing directory (expect 200)
curl -fsS -o /dev/null -w '%{http_code}\n' http://localhost:8080/
```

`POST /api/analyze` and `POST /api/compare` take JSON bodies; request and
response examples are in [`API.md`](API.md).
