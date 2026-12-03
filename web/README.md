# compare-figure web console

Local-first browser console for the compare-figure local Go helper. It uploads
one reference image, creates a drawing run, follows progress over SSE plus a
short poll while the task is active, and offers cancel/resume plus final result
and artifact inspection. All HTTP goes to the helper over same-origin
`/api/v1`; the page never talks to a model provider directly.

Nothing here stores model credentials, and the browser never runs a drawing
task. The optional runner-config editor sends a typed API key only to the local
helper; it is never written to localStorage, a URL or a log. Whether a run
actually executes is the helper's decision: `execution: "runner"` means it was
accepted for execution, while `execution: "unconfigured"` is a register-only
record. The UI renders both states explicitly.

## Requirements

- Node.js >= 20.19 (developed on v24.12.0)
- pnpm (developed on 11.5.2)
- Optionally the Go helper (`go/web`) to talk to a real backend

## Install and run

From the repository root, start the local helper in a separate terminal (Go 1.25+):

```bash
go -C go run ./cmd/compare-figure serve \
  --listen 127.0.0.1:8090 \
  --state-dir ./build/web-helper \
  --config ./build/web-helper/runner.yaml
```

Copy the startup access token into the console's helper connection settings.
The token changes on each helper restart. Leave the browser helper address empty
when using the Vite proxy. Configure the drawing model in the web configuration
editor before starting a real drawing task; that action may incur model charges.
The helper's startup-selected config path cannot be changed through HTTP.

In another terminal, from the repository root:

```bash
cd web
pnpm install
pnpm dev          # http://127.0.0.1:5173
pnpm build        # typecheck + production bundle in web/dist
pnpm typecheck    # vue-tsc only
pnpm preview      # serve the built bundle on :4173
```

`vite.config.ts` proxies `/api/v1` to the helper. Point it elsewhere with:

```bash
CF_HELPER_URL=http://127.0.0.1:8090 pnpm dev
```

The proxy rewrites `Host`, drops `Origin`/`Referer` and normalizes
`Sec-Fetch-Site: same-origin`, because the helper rejects any authority or
origin it did not bind. Both the dev and preview servers bind `127.0.0.1`
only: the header rewrite must never be reachable from a LAN interface. The
built bundle uses relative asset URLs, so it can be served from any path.

The helper does not implement CORS. An absolute helper address in the browser
settings only works when the page itself is served from that helper origin;
for `pnpm dev`/`pnpm preview` leave the address empty and use the proxy.

### Serve the built UI from the helper

After `pnpm build`, pass `--web-root ./web/dist` to the helper command above.
Open the exact `ui_url` printed at startup and paste the startup access token
into the connection settings. Leave the helper address empty for same-origin API
requests. You do not need a separate Vite server for this mode.

The helper defaults to the loopback address `127.0.0.1`. An explicit wildcard
such as `--listen 0.0.0.0:8090` is also supported for LAN access; startup prints
a prominent network exposure warning. The helper provides local runner
execution and model configuration, so use a trusted network and firewall, and
do not expose it directly to the public internet. The browser must open the
exact startup `ui_url` host because Host/Origin checks remain enabled.

### Store location

The shared pnpm store is not writable in every environment. `.npmrc` pins
`store-dir=.pnpm-store` so installs stay inside this checkout (the directory is
git-ignored). Remove that line to use the default store.

If `pnpm` reports `ERR_SQLITE_ERROR: unable to open database file` on a script
run, its dependency pre-check is reading the unwritable default store; invoking
the tool directly works:

```bash
./node_modules/.bin/vue-tsc --noEmit -p tsconfig.json
./node_modules/.bin/vite build
```

## Layout

```text
web/
  index.html
  vite.config.ts     /api/v1 proxy + relative base
  tsconfig.json
  src/
    main.ts
    App.vue          responsive shell (3 columns -> tabbed single column)
    settings.ts      helper origin + access token, localStorage
    api/
      types.ts       wire contract, mirrors go/web
      client.ts      fetch wrapper, Bearer auth, error mapping
      sse.ts         streaming fetch reader with `after` resume + backoff
    lib/
      types.ts       view models over the wire types
      console.ts     page state: tasks, selected task, events, health
      config.ts      runner config projection, redaction/CAS helpers
      demo.ts        synthetic fixtures for layout work
      labels.ts      status/event labels, time formatting
    components/
      TaskList.vue       status filter + counts
      RunLauncher.vue    image upload + label/context/drawing-mode + create
      TaskConfigForm.vue helper connection settings
      ConfigEditor.vue   GET/PUT /config with CAS, write-only key, JSON mode
      StatusFlow.vue     queued -> running -> waiting_input -> accepted
      SessionEvents.vue  cursor-based event list, live stream state
      ArtifactPanel.vue  Bearer-fetched text/image preview
      StatusBadge.vue
```

`src/api/` is the only place that knows URLs. A contract change touches that
directory, not the components.

## Backend contract

Implemented by `go/web`:

```text
GET  /api/v1/health
GET  /api/v1/environment
GET  /api/v1/config
PUT  /api/v1/config              { config, revision }   -> 409 on stale revision
GET  /api/v1/config/schema
POST /api/v1/assets              image upload            -> opaque asset_id
GET  /api/v1/assets/{id}
GET  /api/v1/runs
POST /api/v1/runs                { label } (legacy) or { label, asset_id, context, drawing_mode }
GET  /api/v1/runs/{id}           -> { run, artifacts }
POST /api/v1/runs/{id}/cancel
POST /api/v1/runs/{id}/resume
GET  /api/v1/sessions/{id}/events?after=N&limit=M
GET  /api/v1/sessions/{id}/events/stream?after=N
GET  /api/v1/sessions/{id}/artifacts/{artifactID}
```

Envelope: `{ "version": "compare-figure-web/1", "ok": true, "data": … }` or
`{ …, "ok": false, "error": { "code", "message" } }`. Authentication is
`Authorization: Bearer <48 hex chars>`; the token is minted per `serve` startup
and is never returned by an API response.

The page uses the asset and lifecycle routes directly:

- `POST /assets` sends one image as multipart (no text fields) and receives an
  opaque `asset_id`; the helper fully decodes PNG/JPEG/GIF/WebP and enforces its
  byte, dimension and pixel caps.
- `POST /runs` with `asset_id` creates a real run after a synchronous runner
  precheck; the helper returns `execution: "runner"` and `status: "running"`.
  A request without `asset_id` remains the legacy register-only path and
  rejects `context`/`drawing_mode`.
- `POST /runs/{id}/cancel` requests cooperative cancellation; the returned run
  may still be `running` with `cancel_requested: true` until the runner stops.
- `POST /runs/{id}/resume` retries a `failed`, `cancelled` or `resumable` run in
  the same workspace, reusing `run.json` when present.
- `GET /runs/{id}` returns `{ run, artifacts }`; only an accepted run registers
  deliverables. The detail pane shows final `RunResult` metrics/warnings or the
  structured `RunError`, and artifact bytes are fetched on demand.

The helper permits one active execution at a time, so a second create returns
`409 run_busy` while a run is queued/running. Message insertion, markdown/CSV
import and live drawing remain unimplemented in both layers.

### Runner config editor

`ConfigEditor.vue` uses the already-implemented config endpoints:

- `GET /config` returns a sanitized object plus `revision` and `exists`; secret
  names are replaced by `[redacted]`.
- `PUT /config` sends `{ config, revision }` and is compare-and-swap. A stale
  revision yields `409 revision_conflict`; the UI keeps the draft and asks for
  a reload instead of overwriting.
- The structured form edits top-level `base_url`, `model`, `api`,
  `api_key_env`, `api_key` (password input, write-only), `api_timeout`,
  `stream` and `drawing.mode`. Other keys (session/view/compile/docs/models
  registry) are preserved untouched.
- Leaving the key blank keeps the stored value by sending the placeholder
  back; an explicit checkbox clears it. The JSON mode edits the complete object
  and shows placeholders, not real secrets.
- The helper's config path is fixed by `serve --config`; the page cannot choose
  a path. The helper caps the file at 1 MiB and writes it 0600.

## Security posture

- The browser holds only the helper origin and its access token. Model/API
  configuration stays in the helper's config file; the config editor sends a
  typed key only in the save request and never persists it in browser storage.
- `EventSource` cannot send an `Authorization` header, so the live stream uses a
  streaming `fetch` reader with `credentials: 'omit'` and `redirect: 'error'`.
- Artifacts are attachments behind the Bearer check, so they are fetched as
  blobs and released on close; text previews are capped at 512 KiB.
- Demo fixtures are the default. Switching to "本地 helper" is an explicit
  action; nothing leaves the browser in demo mode.

## Known gaps

- The config editor does not expose every runner field as a form; use JSON mode
  for the `models` registry, checker/session tuning and docs/compile settings.
- The detail pane shows the final result, not a per-round compare history; the
  helper does not expose per-round metrics through this API.
- No message-insert, markdown/CSV import or in-page drawing surface.
- Browser verification is a local build-time harness rather than a checked-in
  test suite: `vue-tsc`, `vite build`, and a headless Chromium pass over
  load/save/CAS/JSON/validation/clear-key plus upload/create/cancel/resume.

## Verify

```bash
cd web && pnpm typecheck && pnpm build
```

Both must pass with no diagnostics. `web/dist/` is git-ignored.

For a real helper smoke test (no model call), start
`build/compare-figure-web serve --listen 127.0.0.1:18090 --state-dir … --config …`,
then `CF_HELPER_URL=http://127.0.0.1:18090 pnpm preview`, and open
`http://127.0.0.1:4173/` with the printed token. The checked-in config editor
flow can be exercised without model credentials; saving only rewrites the
private runner config file.
