# 01: Tracer bullet — watch allowlist VMs, notify on Blocked Request, show bar badge

**What to build:** Deliver the first end-to-end working Omarchy plugin (`service` + `bar-widget`) backed by the Go sidecar. On startup, the Go sidecar discovers local `devvm` instances, watches every `allowlist`-tier **Watched VM**'s network log from EOF (handling log rotation and truncation), normalizes each **Blocked Request** into a per-VM **Target** (`host` for ports `80`/`443`, `host:port` otherwise), coalesces repeated hits into a single **Pending Request** per `(Watched VM, Target)`, and fires a native Omarchy desktop notification (normal urgency, standard auto-dismiss) displaying the VM's display name, Target, hit count, and last-seen time — updating the existing notification via `--replace-id` on repeats. The QML service supervises the Go sidecar over NDJSON stdin/stdout, and the always-visible bar widget reads live state via `serviceFor` to render a quiet icon at `0` pending and a count with urgent accent at `>0`.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Omarchy plugin manifest declares both `service` and `bar-widget` kinds and passes `omarchy plugin validate` with zero errors.
- [ ] Go sidecar discovers local `devvm` instances, watches `allowlist`-tier VMs from EOF, and ignores non-`allowlist` VMs by default.
- [ ] Blocked Requests normalize ports `80` and `443` to bare `host` and non-standard ports to `host:port`, scoped per VM.
- [ ] Repeated Blocked Requests for the same `(Watched VM, Target)` coalesce into one Pending Request with incremented hit count and updated last-seen time, firing one Omarchy notification and updating it in place via `--replace-id`.
- [ ] Log truncation and rotation on a Watched VM's network log are handled without losing subsequent events or crashing the watcher.
- [ ] Untrusted text from logs and VM metadata is rendered strictly as plain text and neutralized before passing to shared Omarchy components or notification sinks; external commands pass arguments as argv arrays.
- [ ] Bar widget stays always visible (quiet icon at `0`, count + urgent accent at `>0`) and passes `omarchy agent look plugin` in both empty and pending states with zero QML errors.
- [ ] Go tests (`go test ./...`) verify discovery filtering, Target normalization, retry-burst coalescing, `--replace-id` notification updates, markup neutralization, and NDJSON snapshot output through injected boundaries.
