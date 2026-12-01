package engine

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const (
	notificationGlyph = "\uF099D"
	pluginID          = "io.github.dahep.devvm-network"
)

// OmarchyNotifier sends desktop notifications using omarchy-notification-send.
type OmarchyNotifier struct {
	run CommandRunner
}

// NewOmarchyNotifier constructs an OmarchyNotifier. If run is nil, exec.CommandContext is used.
func NewOmarchyNotifier(run CommandRunner) *OmarchyNotifier {
	if run == nil {
		run = defaultCommandRunner
	}
	return &OmarchyNotifier{run: run}
}

// Send fires a new notification or updates an existing one via -r <id> when req.NotifyID > 0.
func (n *OmarchyNotifier) Send(ctx context.Context, req PendingRequest) (uint32, error) {
	vmLabel := NeutralizeMarkup(req.VMDisplayName)
	target := NeutralizeMarkup(req.Target)
	lastSeen := NeutralizeMarkup(req.LastSeen)

	headline := fmt.Sprintf("%s: %s", vmLabel, target)
	hitWord := "hit"
	if req.HitCount != 1 {
		hitWord = "hits"
	}
	description := fmt.Sprintf("Blocked %d %s (last %s)", req.HitCount, hitWord, lastSeen)

	args := []string{
		"--app-name", "DevVM Network",
		"-g", notificationGlyph,
		"-u", "normal",
		"-p",
	}
	if req.NotifyID > 0 {
		args = append(args, "-r", strconv.FormatUint(uint64(req.NotifyID), 10))
	}
	args = append(args,
		headline,
		description,
		"--action", "Allow", "omarchy-shell", pluginID, "allow",
		"--action", "Mute", "omarchy-shell", pluginID, "mute",
		"--with", req.VMName, req.Target,
	)

	out, err := n.run(ctx, "omarchy-notification-send", args...)
	if err != nil {
		return req.NotifyID, fmt.Errorf("omarchy-notification-send: %w", err)
	}
	parsed, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 32)
	if err != nil {
		return req.NotifyID, nil
	}
	return uint32(parsed), nil
}

// SendError sends an error notification with neutralized markup and normal urgency.
func (n *OmarchyNotifier) SendError(ctx context.Context, title, body string) error {
	args := []string{
		"--app-name", "DevVM Network",
		"-g", notificationGlyph,
		"-u", "normal",
		NeutralizeMarkup(title),
		NeutralizeMarkup(body),
	}
	if _, err := n.run(ctx, "omarchy-notification-send", args...); err != nil {
		return fmt.Errorf("omarchy-notification-send: %w", err)
	}
	return nil
}
