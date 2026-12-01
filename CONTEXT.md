# devvm-network-notification

An Omarchy shell plugin that watches `devvm` network logs for blocked outbound requests, notifies the user once per `(Watched VM, Target)`, and lets them allow the target in `devvm` or mute future notifications.

## Language

**Watched VM**:
A `devvm` on the `allowlist` network tier that is not ignored, whose network log is actively monitored.
_Avoid_: Registered VM, tracked VM

**Ignored VM**:
A `devvm` explicitly excluded from monitoring by the user so its blocked requests produce neither notifications nor pending items.
_Avoid_: Disabled VM, unregistered VM

**Target**:
The normalized destination of a blocked request: bare `host` for ports `80` and `443`, or `host:port` for any other port. Always scoped to a single VM.
_Avoid_: Host, rule, endpoint, destination

**Blocked Request**:
A single outbound connection attempt rejected by a Watched VM's proxy (`event: "blocked"` in `network.jsonl`).
_Avoid_: Unauthorized request, denied request

**Pending Request**:
An unacted `(Watched VM, Target)` pair awaiting a user decision, tracking the hit count and latest timestamp of its Blocked Requests.
_Avoid_: Unread alert, notification item

**Allow**:
Adding a Target to a Watched VM's per-VM `devvm` allowlist and clearing its Pending Request.
_Avoid_: Whitelist, approve, permit

**Allowed Rule**:
A per-VM custom allowlist entry stored in a VM's `devvm` policy file (`~/.local/share/devvm/vms/<hash>/policy`), excluding built-in and shared-layer policies.
_Avoid_: Global rule, built-in rule

**Mute**:
Suppressing future notifications and Pending Requests for a `(Watched VM, Target)` pair inside the plugin without modifying `devvm` policy; the proxy keeps blocking the Target as before.
_Avoid_: Block, deny, silence
