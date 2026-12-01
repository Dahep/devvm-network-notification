package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dahep/devvm-network-notification/internal/engine"
	"github.com/fsnotify/fsnotify"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve home dir: %v\n", err)
		os.Exit(1)
	}
	vmsDir := filepath.Join(home, ".local", "share", "devvm", "vms")

	discoverer := engine.NewDevvmDiscoverer(vmsDir, nil)
	notifier := engine.NewOmarchyNotifier(nil)
	eng := engine.NewEngine(discoverer, notifier, os.Stdout)

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fsnotify watcher: %v\n", err)
		os.Exit(1)
	}
	defer watcher.Close()

	watchedDirs := make(map[string]bool)
	syncWatches := func() {
		if err := eng.RefreshVMs(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "refresh vms: %v\n", err)
			return
		}
		for _, logPath := range eng.WatchedLogPaths() {
			dir := filepath.Dir(logPath)
			if !watchedDirs[dir] {
				if err := watcher.Add(dir); err == nil {
					watchedDirs[dir] = true
				}
			}
		}
	}

	syncWatches()

	refreshTicker := time.NewTicker(15 * time.Second)
	defer refreshTicker.Stop()

	pollTicker := time.NewTicker(2 * time.Second)
	defer pollTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-watcher.Events:
			if !ok {
				return
			}
			if ev.Has(fsnotify.Write) || ev.Has(fsnotify.Create) || ev.Has(fsnotify.Rename) {
				eng.ProcessPath(ctx, ev.Name)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			fmt.Fprintf(os.Stderr, "watcher error: %v\n", err)
		case <-pollTicker.C:
			eng.PollOnce(ctx)
		case <-refreshTicker.C:
			syncWatches()
		}
	}
}
