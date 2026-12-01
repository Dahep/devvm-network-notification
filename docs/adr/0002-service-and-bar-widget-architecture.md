# Combined `service` and `bar-widget` Omarchy plugin

The plugin ships as both a `service` and a `bar-widget` in `manifest.json` rather than a standalone bar widget or headless service. The `service` stays mounted for the lifetime of `omarchy-shell` to watch `devvm` network logs and send desktop notifications with clickable **Allow** / **Mute** actions even when no popup is open, while the `bar-widget` reads live state from the service to render a pending badge and a management popup for missed alerts, VM opt-out, and muted/allowed entries.
