# Plugin-local mute instead of `devvm network deny`

Muting a noisy blocked Target is stored inside the plugin's own state rather than calling `devvm network deny`. In `devvm`, `deny` writes an explicit deny rule that overrides any allow rule (including future wildcards), whereas the desired behavior is simply to leave the proxy's default-deny intact while stopping notifications. Keeping mutes plugin-local leaves `devvm` network policy untouched and makes unmuting reversible without side effects.
