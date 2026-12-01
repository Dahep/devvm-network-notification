import QtQuick
import Quickshell.Io
import qs.Commons

Item {
  id: root

  property var shell: null
  property var manifest: null

  property int pendingCount: 0
  property var pendingRequests: []
  property var vms: []
  property var watchedVMs: []
  property var muted: []
  property var ignoredVMs: []
  property var allowedRules: []
  property bool sidecarRunning: sidecar.running

  readonly property string sidecarPath:
    root.manifest && root.manifest.__sourceDir
      ? root.manifest.__sourceDir + "/bin/devvm-network-sidecar"
      : ""

  function sendCommand(payload) {
    if (!sidecar.running) {
      return false
    }
    sidecar.write(JSON.stringify(payload) + "\n")
    return true
  }

  function allowRequest(vm, target) {
    return root.sendCommand({ cmd: "allow", vm: vm, target: target })
  }

  function muteRequest(vm, target) {
    return root.sendCommand({ cmd: "mute", vm: vm, target: target })
  }

  function unmuteRequest(vm, target) {
    return root.sendCommand({ cmd: "unmute", vm: vm, target: target })
  }

  function removeAllowedRule(vm, target) {
    return root.sendCommand({ cmd: "remove_allowed", vm: vm, target: target })
  }

  function refreshAllowedRules() {
    return root.sendCommand({ cmd: "refresh_allowed" })
  }

  function setVmIgnored(vmName, ignored) {
    return root.sendCommand({ cmd: "set_vm_ignored", vm: vmName, ignored: !!ignored })
  }

  function handleSnapshotLine(line) {
    var trimmed = line ? line.trim() : ""
    if (trimmed === "") return
    try {
      var msg = JSON.parse(trimmed)
      if (msg && msg.type === "snapshot") {
        root.pendingCount = typeof msg.pendingCount === "number" ? msg.pendingCount : 0
        root.pendingRequests = Array.isArray(msg.pendingRequests) ? msg.pendingRequests : []
        root.vms = Array.isArray(msg.vms) ? msg.vms : []
        root.watchedVMs = Array.isArray(msg.watchedVMs) ? msg.watchedVMs : []
        root.muted = Array.isArray(msg.muted) ? msg.muted : []
        root.ignoredVMs = Array.isArray(msg.ignoredVms) ? msg.ignoredVMs : []
        root.allowedRules = Array.isArray(msg.allowedRules) ? msg.allowedRules : []
      }
    } catch (e) {
      console.warn("devvm-network: failed to parse sidecar snapshot:", e)
    }
  }

  ShellIpc {
    target: "io.github.dahep.devvm-network"

    function allow(vm: string, target: string): string {
      return root.allowRequest(vm, target) ? "ok" : "error: sidecar not running"
    }

    function mute(vm: string, target: string): string {
      return root.muteRequest(vm, target) ? "ok" : "error: sidecar not running"
    }

    function unmute(vm: string, target: string): string {
      return root.unmuteRequest(vm, target) ? "ok" : "error: sidecar not running"
    }

    function setVmIgnored(vm: string, ignored: bool): string {
      return root.setVmIgnored(vm, ignored) ? "ok" : "error: sidecar not running"
    }
  }

  Process {
    id: sidecar
    command: root.sidecarPath !== "" ? [root.sidecarPath] : []
    running: root.sidecarPath !== ""
    stdinEnabled: true

    stdout: SplitParser {
      onRead: function(line) {
        root.handleSnapshotLine(line)
      }
    }

    stderr: SplitParser {
      onRead: function(line) {
        if (line && line.trim() !== "") {
          console.warn("devvm-network-sidecar:", line)
        }
      }
    }

    onExited: function(exitCode, exitStatus) {
      if (root.sidecarPath !== "" && !restartTimer.running) {
        restartTimer.start()
      }
    }
  }

  Timer {
    id: restartTimer
    interval: 2000
    repeat: false
    onTriggered: {
      if (root.sidecarPath !== "" && !sidecar.running) {
        sidecar.running = true
      }
    }
  }
}
