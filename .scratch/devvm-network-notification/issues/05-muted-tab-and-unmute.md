# 05: Muted tab & Unmute

**What to build:** Implement the **Muted** tab in the Management Panel so users can inspect every `(VM, Target)` pair currently muted in the plugin and unmute any entry with one click. Unmuting removes the pair from the plugin's persisted mute list so subsequent Blocked Requests for that Target create a Pending Request and notify again.

**Blocked by:** 03: Management Panel shell & Pending tab

**Status:** ready-for-agent

- [ ] The **Muted** tab lists all muted `(VM, Target)` entries with VM display name, Target, and an **Unmute** button (and a localized empty state when none are muted).
- [ ] Clicking **Unmute** routes through the QML service to the Go sidecar, removes the entry from the persisted mute list, and updates the Muted tab reactively.
- [ ] After unmuting a `(Watched VM, Target)`, a subsequent Blocked Request for that pair creates a Pending Request and triggers a desktop notification again.
- [ ] Unmuting does not modify `devvm` network policy files.
- [ ] Go tests (`go test ./...`) verify Unmute command handling, state persistence after unmute, and re-notification on subsequent Blocked Requests.
