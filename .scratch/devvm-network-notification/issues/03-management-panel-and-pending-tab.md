# 03: Management Panel shell & Pending tab

**What to build:** Clicking the bar widget opens a keyboard-navigable Omarchy `KeyboardPanel` containing four tabs — **Pending**, **VMs**, **Muted**, and **Allowed** — with the **Pending** tab fully functional. Users can inspect every unacted Pending Request (showing VM display name, Target, hit count, and last-seen time) and click **Allow** or **Mute** directly from the panel, routing through the same Go sidecar commands as notification actions. All UI text uses the plugin's `i18n` catalog via `Commons.Translations`, plain-text rendering, Omarchy theme tokens, and reduced-motion-safe animations.

**Blocked by:** 02: Notification Allow & Mute actions, state persistence, and external-allow auto-clear

**Status:** ready-for-agent

- [ ] Clicking the bar widget opens and closes a `KeyboardPanel` with four tabs: **Pending**, **VMs**, **Muted**, and **Allowed** (with clean placeholder states for tabs not yet populated).
- [ ] The **Pending** tab displays each unacted Pending Request with VM name, Target, hit count, last-seen time, and working **Allow** and **Mute** buttons.
- [ ] Clicking **Allow** or **Mute** in the Pending tab routes through the QML service to the Go sidecar and updates both the panel list and the bar badge reactively.
- [ ] An empty Pending tab displays a clear localized empty state.
- [ ] All user-facing strings come from the plugin's `i18n` catalog via `Commons.Translations`, numbers/dates respect `Commons.I18n` locale formatting, and all `Text` items set `Text.PlainText`.
- [ ] `omarchy plugin validate` and `omarchy agent look plugin` pass with zero QML errors across empty and populated Pending states.
