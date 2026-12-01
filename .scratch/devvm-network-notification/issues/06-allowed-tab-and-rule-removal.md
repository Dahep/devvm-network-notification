# 06: Allowed tab & per-VM Allowed Rule removal

**What to build:** Implement the **Allowed** tab in the Management Panel showing each VM's per-VM custom **Allowed Rules** (read from `devvm network --json`, strictly excluding built-in and shared-layer policies) with a **Remove** button on each rule. Clicking **Remove** runs per-VM `devvm network rm <target> --no-input` in the VM's folder and refreshes the list; if removal fails, the rule stays displayed and an error notification is surfaced.

**Blocked by:** 03: Management Panel shell & Pending tab

**Status:** ready-for-agent

- [ ] Opening or refreshing the **Allowed** tab loads per-VM custom **Allowed Rules** from `devvm network --json` for each VM, showing only rules from the VM's own per-VM policy source and excluding built-in and shared-layer policies.
- [ ] Each Allowed Rule row displays the VM name, rule Target, and a **Remove** button (with a localized empty state when no per-VM rules exist).
- [ ] Clicking **Remove** runs `devvm network rm <target> --no-input` with the VM's directory as working directory and refreshes the VM's Allowed Rules upon success.
- [ ] Allowing a Target from a notification or the Pending tab refreshes the Allowed tab so newly granted rules appear without a manual reload.
- [ ] If `devvm network rm` fails, the rule remains visible and an error notification is shown.
- [ ] Go tests (`go test ./...`) verify filtering of `devvm network --json` to per-VM rules only, exact `devvm network rm` argv and working directory, and error retention on failure.
