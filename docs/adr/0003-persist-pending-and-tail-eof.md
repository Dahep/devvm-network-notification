# Persist Pending Requests and tail `network.jsonl` from EOF

On service startup (login or `omarchy-shell` reload), the watcher seeks to the end of each Watched VM's `network.jsonl` rather than replaying historical log lines, while restoring unacted Pending Requests from the plugin's local state file without re-toasting them. Replaying logs on boot would either flood notifications or resurrect already-dismissed entries, whereas tailing from EOF alone would lose unacted items across shell reloads.
