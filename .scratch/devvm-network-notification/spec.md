# DevVM Network Notification Plugin

Status: ready-for-agent

## Problem Statement

When running coding agents and development workloads inside `devvm` virtual machines on the `allowlist` network tier, outbound requests to hosts not on the allowlist are silently blocked by the VM's proxy. Discovering why a tool failed or hung requires manually switching to a terminal, running `devvm network log --blocked` inside the right VM folder, and deciding whether to allow the host or ignore the noise. Meanwhile, noisy telemetry endpoints retry repeatedly (sometimes every second), making raw log tailing impractical without deduplication and per-target muting.

## Solution

Build an Omarchy shell plugin (combining a background `service` and a `bar-widget`) backed by a Go sidecar engine that automatically monitors every `allowlist`-tier **Watched VM** for **Blocked Requests**. For each unacted `(Watched VM, Target)` pair, the plugin sends a single native Omarchy desktop notification showing the VM, Target, hit count, and last-seen timestamp, with clickable **Allow** and **Mute** actions (and appears in Omarchy's notification history). Clicking **Allow** adds the Target to that VM's per-VM `devvm` allowlist; clicking **Mute** suppresses future notifications for that `(Watched VM, Target)` inside the plugin without altering `devvm`'s network policy. An always-visible bar widget displays the count of **Pending Requests** and opens a keyboard-navigable Management Panel with four tabs: **Pending**, **VMs**, **Muted**, and **Allowed**.

## User Stories

1. As a developer running `devvm` instances, I want the plugin to automatically discover all local `devvm` instances and watch every `allowlist`-tier VM by default, so that I receive alerts without manually registering VMs or entering paths.
2. As a developer, I want non-`allowlist` VMs (such as `open`, `internet`, or `none`) to be excluded from monitoring by default, so that I only receive alerts from allowlist-confined VMs.
3. As a developer, I want to toggle any `allowlist`-tier VM between **Watched VM** and **Ignored VM**, so that I can silence noisy or temporary VMs without changing their `devvm` network tier.
4. As a developer, I want newly created `devvm` instances or VMs whose network tier changes to `allowlist` while `omarchy-shell` is running to be picked up automatically, so that I never have to reload the shell or click refresh to start monitoring them.
5. As a developer, I want a VM that is removed or switched away from the `allowlist` tier to stop being actively tailed, so that stale watchers do not accumulate.
6. As a developer, I want to receive a native Omarchy desktop notification when a Watched VM logs a **Blocked Request** for a **Target** that is neither already pending nor muted, so that I am immediately aware of blocked traffic and can review past alerts in Omarchy's notification history.
7. As a developer, I want each notification to display the VM's human-readable name (alias, falling back to VM name), the normalized Target, the hit count, and the last-seen time, so that I have enough context to decide immediately.
8. As a developer, I want standard web ports (`80` and `443`) to normalize to bare `host` while non-standard ports normalize to `host:port`, so that Targets match `devvm network allow` conventions cleanly.
9. As a developer, I want repeated Blocked Requests for the same `(Watched VM, Target)` to coalesce into a single **Pending Request** and notify only once until acted on (updating the existing notification's hit count and last-seen time via replace-id), so that aggressive retry loops never spam my desktop.
10. As a developer, I want notifications to use normal urgency with standard auto-dismiss rather than staying stuck on screen, so that alerts do not interrupt deep work when I can still catch them in the bar widget.
11. As a developer, I want clickable **Allow** and **Mute** action buttons directly on each desktop notification, so that I can resolve a Blocked Request in one click without opening a terminal or panel.
12. As a developer, I want clicking **Allow** on a notification or in the Pending tab to run `devvm network allow` for that Target on that specific VM only and clear its Pending Request, so that the VM can immediately reach the host on its next request without affecting other VMs.
13. As a developer, I want clicking **Mute** on a notification or in the Pending tab to record `(Watched VM, Target)` in the plugin's own mute list and clear its Pending Request without calling `devvm network deny`, so that the proxy keeps blocking the Target as before while notifications stop and future wildcard allows are not overridden.
14. As a developer, I want an **Allow** failure (for example, if `devvm` returns a non-zero exit code) to keep the item in Pending and surface a clear error notification, so that a failed allow never silently disappears.
15. As a developer, I want Pending Requests, Muted entries, and Ignored VMs to persist across `omarchy-shell` reloads and reboots, so that unacted alerts and preferences are never lost.
16. As a developer, I want the service to tail each Watched VM's network log from EOF on startup and restore persisted Pending Requests without re-toasting them, so that logging in or reloading the shell never causes a notification storm.
17. As a developer, I want a Pending Request to auto-clear if the VM's network log later records an allowed event (`tunnel`, `intercept`, or `forward`) for that same Target, so that allowing a host from the terminal keeps the plugin's queue accurate automatically.
18. As a developer, I want the bar widget to remain always visible — showing a quiet icon when zero Pending Requests exist and displaying the pending count with Omarchy's urgent accent when one or more are pending — so that I can always open the Management Panel even when the queue is empty.
19. As a developer, I want clicking the bar widget to open a keyboard-navigable Management Panel with four tabs: **Pending**, **VMs**, **Muted**, and **Allowed**, so that I have one place to manage every aspect of VM network notifications.
20. As a developer, I want the **Pending** tab to list every unacted Pending Request with its VM name, Target, hit count, last-seen time, and **Allow** / **Mute** buttons, so that I can act on notifications I missed or let expire.
21. As a developer, I want the **VMs** tab to list all discovered VMs with their current network tier, a **Stop**/**Start** button that stops a running VM or launches a stopped one, and a Watch/Ignore toggle on `allowlist`-tier VMs, so that I can see which VMs are monitored, opt out of specific ones, and control their running state from the panel.
22. As a developer, I want the **Muted** tab to list all muted `(VM, Target)` pairs with an **Unmute** button, so that I can re-enable notifications for a previously muted Target at any time.
23. As a developer, I want the **Allowed** tab to list each VM's per-VM custom **Allowed Rules** (excluding built-in and shared-layer policies) with a **Remove** button that revokes the rule via `devvm network rm`, so that I can audit and clean up host access I granted to individual VMs.
24. As a developer, I want untrusted text coming from network logs or VM metadata (such as malformed hostnames containing markup) to be rendered strictly as plain text and neutralized before passing into shared components or notifications, so that a compromised VM cannot inject rich text or shell commands into `omarchy-shell`.
25. As a developer, I want the plugin to follow Omarchy's active theme, reduced-motion settings, and live translation catalog conventions, so that it looks and behaves like a first-party Omarchy shell plugin.

## Implementation Decisions

- **Plugin Architecture**: Package the plugin as a standard Omarchy plugin declaring both `service` and `bar-widget` kinds. The `service` entry point stays loaded for the lifetime of `omarchy-shell` to supervise the Go sidecar and expose IPC; the `bar-widget` entry point looks up the service via Omarchy's plugin shell API (`serviceFor`) to bind live state and render the bar indicator and Management Panel (`KeyboardPanel`).
- **Go Sidecar Engine**: Implement all domain logic, VM discovery, filesystem watching, log tailing, state persistence, and external command execution (`devvm`, `omarchy-notification-send`) in a Go binary supervised by the QML service over newline-delimited JSON on stdin (commands) and stdout (state snapshots and error events).
- **Single-Writer IPC Flow**: Expose an `IpcHandler` on the QML service supporting `allow` and `mute` actions invoked by Omarchy desktop notification `--action` buttons (`omarchy-shell <pluginId> allow|mute <vm> <target>`). Every mutation — whether triggered by a notification click or by a button in the Management Panel — routes through the QML service to the single Go sidecar over stdin, eliminating concurrent state-file writers and race conditions.
- **VM Discovery & Watching**: Discover local `devvm` instances from `devvm`'s local VM metadata and `devvm ls --json`, refreshing automatically via filesystem watch / lightweight periodic reconciliation so newly created VMs, deleted VMs, and network-tier transitions are reflected without a shell restart. Watch every `allowlist`-tier VM that is not in the Ignored VM set.
- **Log Tailing & Cold Start**: Watch each Watched VM's structured JSONL network log using native filesystem notifications, seeking to EOF on startup and handling log truncation or rotation gracefully. Parse `event: "blocked"` entries into normalized per-VM Targets (`host` for ports `80`/`443`, `host:port` otherwise). On `tunnel`, `intercept`, or `forward` events matching an existing Pending Request's `(VM, Target)`, automatically clear that Pending Request.
- **Deduplication & Notification Lifecycle**: Track one Pending Request per `(Watched VM, Target)` with `hitCount`, `firstSeen`, `lastSeen`, and the active Omarchy notification ID (captured via `--print-id`). Fire a desktop notification on the first Blocked Request and update it in place via `--replace-id` when repeats arrive while unacted; never fire a fresh notification burst on retries. Suppress notifications and Pending Request creation for any `(VM, Target)` present in the plugin-local Mute list.
- **Plugin-Local State Persistence**: Persist Ignored VMs, Muted `(VM, Target)` pairs, and unacted Pending Requests atomically (write-temp-and-rename) to a plugin-owned JSON state file under the user's XDG state/config directory. On startup, restore persisted state without re-toasting restored Pending Requests.
- **Per-VM Allowed Rules**: Read per-VM custom **Allowed Rules** from `devvm network --json` (filtering to each VM's per-VM policy source, excluding built-in and shared-layer policies). Executing **Allow** runs `devvm network allow <target>` with the VM's working directory (never `-g`); executing **Remove** runs `devvm network rm <target>` in the VM's working directory and refreshes the Allowed Rules list.
- **UI & Safety Conventions**:
  - The bar widget stays always visible with a Nerd Font Material Design glyph, displaying the pending count and urgent state when `pendingCount > 0`.
  - Clicking the bar widget toggles a `KeyboardPanel` containing four tabs: **Pending**, **VMs**, **Muted**, and **Allowed**.
  - All QML text elements use `Text.PlainText`; all dynamic strings passed to shared Omarchy components or notification sinks are sanitized, and external CLI invocations pass arguments as argv arrays rather than shell-interpolated strings.
  - All user-facing strings live in the plugin's `i18n` catalog read via `Commons.Translations`, and any custom animations use `Style.duration(...)` and Omarchy easing curves.

## Testing Decisions

- **What Makes a Good Test**: Tests verify observable external behavior through public seams — given a sequence of discovered VMs, appended JSONL log events, and user/IPC commands, assert the emitted state snapshots, persisted state on disk, and exact argv invocations sent to `devvm` and `omarchy-notification-send`. Do not test private helper internals or mock Qt/QML internals.
- **Primary Seam — Go Engine & Controller Suite (`go test`)**: Inject external command execution (`devvm` CLI, `omarchy-notification-send`) and clock at the engine boundary, and run against real temporary directories/filesystems. Cover:
  - Target normalization (ports `80`/`443` vs custom ports, malformed lines, markup-shaped hostnames).
  - Deduplication and retry bursts (single notification, `--replace-id` updates, hit count and last-seen progression).
  - Allow flow (per-VM working directory, exact argv, clearing Pending, error retention on CLI failure).
  - Mute / Unmute flow (plugin-local suppression without calling `devvm network deny`, re-notifying after Unmute).
  - External allow auto-clearing when `tunnel`/`intercept`/`forward` events arrive.
  - Cold-start persistence (restoring Pending/Muted/Ignored without re-toasting, tailing from EOF, log rotation/truncation).
  - Dynamic VM discovery (new `allowlist` VM added, non-`allowlist` skipped, tier change, Ignored VM opt-out).
  - Allowed Rules loading (per-VM rules only, excluding built-in/layer policies) and Remove (`devvm network rm`).
  - Stdin/stdout NDJSON protocol round-trips.
- **Secondary Seam — Omarchy Shell & Visual Verification**: Run `omarchy plugin validate` and `omarchy agent look plugin` (including `--set` overrides for empty `0` pending, active pending count, and panel views) to verify manifest schema, QML compilation, theme alignment, and zero runtime QML errors.
- **Prior Art**: This is a greenfield repository with no existing test suite; the Go standard `testing` package (`go test ./...`) plus Omarchy's built-in `omarchy plugin validate` / `omarchy agent look plugin` harness establish the baseline.

## Out of Scope

- Global (`-g`) allowlist or global mute rules across all VMs.
- Writing `devvm network deny` rules or modifying `devvm` built-in/shared-layer policy files.
- Narrowing allow rules by HTTP `--method`, `--path`, or wildcard `*.domain` patterns from the UI.
- Restarting or deleting VMs, or switching a VM's network tier from the plugin.
- Filtering or inspecting allowed traffic history (only blocked traffic triggers alerts; allowed events are observed solely to auto-clear matching Pending Requests).
- Publishing or packaging for the Omarchy Plugin Marketplace (can be added later once the plugin is built and validated locally).

## Further Notes

- Domain terminology is anchored in `CONTEXT.md` at the repository root.
- Architectural trade-offs are recorded in `docs/adr/0001-plugin-local-mute.md` through `docs/adr/0005-go-sidecar-engine.md`.
- Because `devvm` commands are folder-scoped (`devvm network allow`, `devvm network rm`, `devvm network --json`), the Go sidecar must execute them with the target VM's `dir` (from `vm.json` / `devvm ls --json`) as the process working directory and pass `--no-input` so `devvm` never blocks waiting for interactive prompts.

## Comments

- 2026-12-16: User requested buttons in the VMs tab that stop a running VM and launch a stopped one. This supersedes the previous start/stop lifecycle exclusion in Out of Scope and extends user story 21; restarting and deleting VMs, and switching network tier, remain out of scope.
