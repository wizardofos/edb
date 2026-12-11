# edb: energy dashboard

A web dashboard for one household's electricity and gas, reading from
[p1api](https://github.com/wizardofos/p1api). It shows live power to and from
the grid and gas (Now), and totals with charts per Day, Month and Year, in
light and dark mode.

Built the way [Arcane](https://github.com/getarcaneapp/arcane) is: a Go backend
(Echo + Huma) that embeds a static SvelteKit 5 frontend (Tailwind CSS 4,
mode-watcher), shipped as one small binary in one Docker image.

```
 browser ──► edb (Go, :3000) ──► p1api (:8080) ──► Postgres
   ▲           │  /api/live         /api/v1/readings/latest
   │           │  /api/energy/usage /api/v1/energy/usage
   └── SSE ────┘  /api/gas/usage    /api/v1/gas/usage, /gas/latest
```

## Layout

| Path | What |
|---|---|
| `backend/cmd/edb` | Entry point: config, HTTP server, graceful shutdown |
| `backend/internal/p1` | Client for the p1api REST API |
| `backend/internal/live` | Polls p1api about once a second while a browser listens, and fans snapshots out |
| `backend/internal/api` | `/api` endpoints, with OpenAPI docs at `/api/docs` |
| `backend/frontend` | Embeds the built frontend (`dist/`) and serves it |
| `frontend` | SvelteKit app |
| `docker` | Dockerfile and compose example |

## API

| Path | Description |
|---|---|
| `GET /api/health` | edb status and whether p1api answers |
| `GET /api/live` | Server-Sent Events: a `snapshot` about once a second with import/export kW, net kW, per-phase values, meter totals and the latest gas reading |
| `GET /api/power/recent` | Import/export kW over the last `minutes` (default 10), at most `points` (default 600), to seed the live chart |
| `GET /api/period/{day,month,year}` | One calendar period in `EDB_TZ` with totals and every bucket filled (hours of a day, days of a month, months of a year), plus `prev`/`next` dates. `date` picks any day inside it (default today) |
| `GET /api/energy/usage` | kWh used, returned and net per `bucket` (`hour`, `day`, `week`, `month`, `year`), with `from`, `to`, `limit`, `order` |
| `GET /api/gas/usage` | m³ per `bucket`, same parameters |
| `GET /api/docs` | Interactive API docs |

Buckets use the time zone in `EDB_TZ`.

## Configuration

| Env | Default | |
|---|---|---|
| `P1API_URL` | `http://localhost:8080` | Base URL of p1api |
| `EDB_LISTEN` | `:3000` | Listen address |
| `EDB_TZ` | `Europe/Amsterdam` | Time zone for day, month and year totals |
| `EDB_POLL_INTERVAL` | `1s` | How often the live stream reads p1api |
| `EDB_GAS_POLL_INTERVAL` | `30s` | How often it reads the latest gas capture |
| `EDB_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## Run with Docker

```sh
docker compose -f docker/compose.yaml up -d --build
```

Then open `http://<server>:3000`. The compose file expects p1api on the same
host. p1api listens on `127.0.0.1:8080` by default, which a container cannot
reach: start it with `P1API_LISTEN=0.0.0.0:8080` (or the Docker bridge
address, usually `172.17.0.1:8080`), or set `P1API_URL` to wherever it runs.

## Develop

Needs Go 1.26+, Node 22+ and pnpm.

```sh
pnpm install

# Terminal 1: backend without the embedded frontend
cd backend && P1API_URL=http://localhost:8080 go run -tags exclude_frontend ./cmd/edb

# Terminal 2: frontend with hot reload on :5173, proxying /api to :3000
pnpm dev
```

No meter? Run p1api with `--replay tests/telegrams/gas_capture.txt` (see its README).

Checks:

```sh
cd backend && go test -tags exclude_frontend ./...
pnpm check
```

A full binary with the frontend inside: `pnpm build && cd backend && go build ./cmd/edb`.
