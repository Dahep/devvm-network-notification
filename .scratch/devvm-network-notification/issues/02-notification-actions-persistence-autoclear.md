# 02: Notification Allow & Mute actions, state persistence, and external-allow auto-clear

**What to build:** Make desktop notifications actionable end to end and make plugin state durable across restarts. Each Blocked Request notification includes clickable **Allow** and **Mute** buttons that invoke the QML service's `IpcHandler`, which forwards commands to the single Go sidecar over stdin. **Allow** runs per-VM `devvm network allow` (with `--no-input` in the VM's folder) and clears the Pending Request on success, or keeps it pending and sends an error notification on failure. **Mute** records `(Watched VM, Target)` in the plugin-local mute list (without calling `devvm network deny`), clears the Pending Request, and suppresses future notifications and Pending Requests for that pair. Pending Requests, Muted entries, and Ignored VMs persist atomically across `omarchy-shell` reloads and reboots (restoring Pending Requests without re-toasting), and any Pending Request auto-clears when the VM's network log later records an allowed event (`tunnel`, `intercept`, or `forward`) for that Target.

**Blocked by:** 01: Tracer bullet — watch allowlist VMs, notify on Blocked Request, show bar badge

**Status:** ready-for-agent

- [ ] Desktop notifications include clickable **Allow** and **Mute** actions wired through `omarchy-shell <pluginId> allow|mute <vm> <target>` into the QML service's `IpcHandler` and forwarded to the Go sidecar.
- [ ] Executing **Allow** runs per-VM `devvm network allow <target> --no-input` in the target VM's directory (never `-g`) and removes the Pending Request upon success.
- [ ] If `devvm network allow` exits non-zero, the Pending Request remains in the queue and an error notification is shown.
- [ ] Executing **Mute** adds `(Watched VM, Target)` to the plugin-local mute list without calling `devvm network deny`, clears the Pending Request, and suppresses future notifications and Pending Requests for that pair.
- [ ] Pending Requests, Muted entries, and Ignored VMs persist atomically to disk and restore on startup without re-toasting restored Pending Requests.
- [ ] When a Watched VM's network log emits an allowed event (`tunnel`, `intercept`, or `forward`) matching an active Pending Request's Target, that Pending Request clears automatically and updates the bar badge.
- [ ] Go tests (`go test ./...`) cover Allow success/failure, plugin-local Mute suppression, atomic persistence round-trips without re-toasting, and auto-clear on external allow events.
