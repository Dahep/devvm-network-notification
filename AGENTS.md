# devvm-network-notification

## Agent skills

### Issue tracker

Local markdown files under `.scratch/<feature-slug>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five canonical roles (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context (`CONTEXT.md` at repo root and `docs/adr/`). Per the `domain-modeling` skill.

### Model pins

Pinned agents live in `~/.config/opencode/agent/*.md`; dispatch names a seat (`runner-review`, `diff-reviewer`, `arch-critic-lean`), never a model, and the seat's def carries its provider. Pin changes go through the `model-rotation` skill — setup never writes a pin.
