package main

import (
	"bufio"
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

	statePath, err := engine.DefaultStatePath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve state path: %v\n", err)
		os.Exit(1)
	}
	store := engine.NewFileStateStore(statePath)

	discoverer := engine.NewDevvmDiscoverer(vmsDir, nil)
	notifier := engine.NewOmarchyNotifier(nil)
	eng := engine.NewEngine(discoverer, notifier, os.Stdout, engine.WithStateStore(store))
	defer func() {
		cancel()
		eng.Wait()
	}()

	go func() {
		defer cancel()
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if ctx.Err() != nil {
				return
			}
			eng.HandleCommandLineAsync(ctx, scanner.Text())
		}
		if err := scanner.Err(); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "stdin reader: %v\n", err)
		}
	}()

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Fprintf(os.Stderr, "fsnotify watcher: %v\n", err)
		os.Exit(1)
	}
	defer watcher.Close()

	watchedDirs := make(map[string]bool)
	if info, err := os.Stat(vmsDir); err == nil && info.IsDir() {
		if err := watcher.Add(vmsDir); err == nil {
			watchedDirs[vmsDir] = true
		}
	}

	syncWatches := func() {
		if err := eng.ReconcileVMs(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "reconcile vms: %v\n", err)
			return
		}
		if err := eng.RefreshAllowedRules(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "refresh allowed rules: %v\n", err)
		}
		desired := make(map[string]bool)
		if info, err := os.Stat(vmsDir); err == nil && info.IsDir() {
			desired[vmsDir] = true
			if entries, err := os.ReadDir(vmsDir); err == nil {
				for _, entry := range entries {
					if entry.IsDir() {
						desired[filepath.Join(vmsDir, entry.Name())] = true
					}
				}
			}
		}
		for _, logPath := range eng.WatchedLogPaths() {
			desired[filepath.Dir(logPath)] = true
		}

		for dir := range desired {
			if !watchedDirs[dir] {
				if err := watcher.Add(dir); err == nil {
					watchedDirs[dir] = true
				}
			}
		}
		for dir := range watchedDirs {
			if !desired[dir] {
				_ = watcher.Remove(dir)
				delete(watchedDirs, dir)
			}
		}
	}

	syncWatches()

	refreshTicker := time.NewTicker(5 * time.Second)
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
			base := filepath.Base(ev.Name)
			parent := filepath.Dir(ev.Name)
			if parent == vmsDir || base == "vm.json" || base == "policy" || base == "logs" {
				if ev.Has(fsnotify.Create) || ev.Has(fsnotify.Write) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
					syncWatches()
				}
				continue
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
