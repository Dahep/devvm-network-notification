# Route notification actions through `Service.qml`'s `IpcHandler`

Clickable **Allow** and **Mute** buttons on desktop notifications invoke `omarchy-shell <pluginId> allow|mute <vm> <target>` rather than running `devvm` or mutating state files directly from a helper script. Routing every mutation through `Service.qml`'s `IpcHandler` keeps a single state writer in `omarchy-shell`, avoids file-locking races between toast clicks and the bar panel, and updates the bar badge and popup reactively.
