# 04: VMs tab, Ignored VM toggle, and live VM discovery

**What to build:** Implement the **VMs** tab in the Management Panel and live VM reconciliation in the Go sidecar. The **VMs** tab lists every discovered `devvm` instance with its current network tier (`allowlist`, `open`, `internet`, `none`) and a Watch/Ignore toggle on `allowlist`-tier VMs so users can opt out of specific VMs as **Ignored VMs** (persisted across restarts). In the background, the Go sidecar continuously detects newly created VMs, removed VMs, and network-tier changes so watchers start or stop automatically and the VMs tab stays current without reloading `omarchy-shell`.

**Blocked by:** 03: Management Panel shell & Pending tab

**Status:** ready-for-agent

- [ ] The **VMs** tab lists all discovered VMs with their display name and network tier badge.
- [ ] Each `allowlist`-tier VM has a Watch/Ignore toggle; toggling to **Ignored VM** persists the choice, stops watching that VM's log, and suppresses future notifications and Pending Requests from it.
- [ ] Toggling an Ignored VM back to **Watched VM** persists the choice and resumes tailing its network log from EOF.
- [ ] Non-`allowlist` VMs are shown with their tier and clearly marked as not on the `allowlist` tier.
- [ ] Newly created `allowlist` VMs, deleted VMs, and VMs transitioning into or out of the `allowlist` tier are detected automatically while `omarchy-shell` is running, updating active log watchers and the VMs tab without a reload.
- [ ] Go tests (`go test ./...`) verify Watch/Ignore toggling, persistence of Ignored VMs, and live reconciliation when VMs are added, removed, or change network tier.
