# LGTM backend

This Go service accepts Rust source, compiles it to `wasm32-wasip1`, executes it with Wasmtime, and uploads `source.rs` and `output.txt` as a pinned IPFS directory. It runs on Linux because the compiler sandbox uses Bubblewrap.

## API

`GET /healthz` returns 204.

`POST /api/v1/execute` takes JSON such as:

```json
{"code":"fn main() { println!(\"Hello from LGTM\"); }"}
```

A successful response contains `output`, `stderr`, `cid`, `ipfs_url`, `compile_duration_ms`, `execution_duration_ms`, and `trace_id`. A failed Rust compilation or execution returns HTTP 422 with `error`, `message`, `details`, and, when sharing succeeds, `cid` and `ipfs_url`. The shared `output.txt` contains captured output or diagnostics. An IPFS failure after a successful run returns 502. Invalid input returns 400, an unsupported media type returns 415, and a full two-job pool returns 429 with `Retry-After: 1`.

The request body is limited to 128 KiB and decoded source to 64 KiB. Compilation has a 20-second deadline. Wasmtime has a 5-second deadline, a 10 MiB guest linear-memory limit, and a shared 10 KiB stdout/stderr limit. WASI receives no directory or network capability. Bubblewrap gives `rustc` a read-only toolchain, system libraries, and only a private writable job directory. If sandbox setup fails, compilation stops.

## Linux VM setup

Install Go 1.23 or newer, Rust with the `wasm32-wasip1` target, Bubblewrap, Wasmtime, and a local Kubo node. Check these tools inside the evaluation VM; this repository does not install them yet. Bubblewrap needs working user namespaces on that VM. The backend does not support unsandboxed compilation.

Set `IPFS_API_URL` to Kubo's private RPC endpoint (default `http://localhost:5001`) and `IPFS_GATEWAY_URL` to the browser-facing gateway (default `http://ipfs.lgtm.local`). The Kubo RPC endpoint must stay private. OpenTelemetry OTLP/HTTP uses standard `OTEL_EXPORTER_OTLP_*` environment variables; its default endpoint is `localhost:4318`. The Collector may be unavailable during local development, but the final VM test must confirm metric, trace, and log correlation.

From the repository root on Linux, run `make start-backend` to start a local offline Kubo node and the backend together. Press Ctrl-C to stop both. This local mode keeps IPFS data in `~/.ipfs-lgtm-test`; its gateway is `http://127.0.0.1:8081`. You can also run `go run ./cmd` from `backend/` when Kubo is already running. The server listens on port 8080. Submit a program with:

```sh
curl -i http://localhost:8080/api/v1/execute \
  -H 'Content-Type: application/json' \
  -d '{"code":"fn main() { println!(\"Hello from LGTM\"); }"}'
```

Run `go test ./...`, `go test -race ./...`, and `go vet ./...`. The local Go tests use fakes and do not require the Linux tools. In the VM, verify a successful program, syntax error, panic, infinite loop, large output, unavailable Kubo, and IPFS retrieval of both files. Confirm traces and metrics in the Collector/Grafana stack. Public gateway access depends on the Kubo node's peer connectivity.
