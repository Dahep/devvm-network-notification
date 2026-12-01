import QtQuick
import Quickshell.Io
import qs.Commons

Item {
  id: root

  property var shell: null
  property var manifest: null

  property int pendingCount: 0
  property var pendingRequests: []
  property var watchedVMs: []
  property bool sidecarRunning: sidecar.running

  readonly property string sidecarPath:
    root.manifest && root.manifest.__sourceDir
      ? root.manifest.__sourceDir + "/bin/devvm-network-sidecar"
      : ""

  function handleSnapshotLine(line) {
    var trimmed = line ? line.trim() : ""
    if (trimmed === "") return
    try {
      var msg = JSON.parse(trimmed)
      if (msg && msg.type === "snapshot") {
        root.pendingCount = typeof msg.pendingCount === "number" ? msg.pendingCount : 0
        root.pendingRequests = Array.isArray(msg.pendingRequests) ? msg.pendingRequests : []
        root.watchedVMs = Array.isArray(msg.watchedVMs) ? msg.watchedVMs : []
      }
    } catch (e) {
      console.warn("devvm-network: failed to parse sidecar snapshot:", e)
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
