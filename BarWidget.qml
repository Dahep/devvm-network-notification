import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "ui"

BarWidget {
  id: root
  moduleName: "io.github.dahep.devvm-network"

  // Overrideable for offscreen preview verification (`--set previewPendingCount=3`)
  property int previewPendingCount: -1
  property var previewPendingRequests: null
  property int activeTab: 0

  readonly property var netService:
    bar && bar.shell ? bar.shell.serviceFor("io.github.dahep.devvm-network") : null

  readonly property int effectivePendingCount:
    previewPendingCount >= 0
      ? previewPendingCount
      : (netService && typeof netService.pendingCount === "number" ? netService.pendingCount : 0)

  readonly property var effectivePendingRequests: {
    if (Array.isArray(previewPendingRequests)) return previewPendingRequests
    if (netService && Array.isArray(netService.pendingRequests) && netService.pendingRequests.length > 0) {
      return netService.pendingRequests
    }
    if (previewPendingCount > 0) {
      var samples = []
      var nowIso = new Date().toISOString()
      for (var i = 0; i < previewPendingCount; i++) {
        samples.push({
          key: "preview-" + i,
          vmName: "devvm-alpha",
          vmDisplayName: "devvm-alpha",
          target: i === 0 ? "api.github.com" : (i === 1 ? "registry.npmjs.org" : "example.org:8443"),
          hitCount: i + 1,
          lastSeen: nowIso
        })
      }
      return samples
    }
    return netService && Array.isArray(netService.pendingRequests) ? netService.pendingRequests : []
  }

  readonly property color popupForeground: Commons.Color.popups.text
  readonly property string contentFontFamily: bar ? bar.fontFamily : Style.font.family

  // Popout contract expected by Bar.findPanelWidget / Bar.requestPopout
  readonly property bool opened: panelHost.opened
  readonly property bool popoutSwitchClosing: panelHost.popoutSwitchClosing

  function open() { panelHost.open() }
  function close() { panelHost.close() }
  function closeForPopoutSwitch() { panelHost.closeForPopoutSwitch() }
  function togglePanel() { panelHost.toggle() }

  function stepTab(delta) {
    var count = 4
    root.activeTab = ((root.activeTab + delta) % count + count) % count
  }

  function refreshAllowedIfVisible() {
    if (root.opened && root.activeTab === 3 && root.netService && typeof root.netService.refreshAllowedRules === "function") {
      root.netService.refreshAllowedRules()
    }
  }

  onActiveTabChanged: refreshAllowedIfVisible()
  onOpenedChanged: refreshAllowedIfVisible()

  visible: true
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  Commons.Translations {
    id: translations
    directory: Qt.resolvedUrl("i18n")
  }

  BarIconButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: "\u{F099D}"
    labelText: root.effectivePendingCount > 0 && !(root.bar && root.bar.vertical)
      ? Commons.I18n.formatNumber(root.effectivePendingCount)
      : ""
    active: root.effectivePendingCount > 0
    tooltipText: root.effectivePendingCount > 0
      ? translations.tn("tooltip.pending", root.effectivePendingCount).arg(Commons.I18n.formatNumber(root.effectivePendingCount))
      : translations.t("tooltip.empty")
    onPressed: function(mouseButton) {
      if (mouseButton === Qt.LeftButton) {
        root.togglePanel()
      }
    }
  }

  Panel {
    id: panelHost
    bar: root.bar
    moduleName: root.moduleName
    settings: root.settings
    manageIpc: false
    ipcTarget: ""

    KeyboardPanel {
      id: keyboardPanel
      anchorItem: button
      owner: root
      bar: root.bar
      open: panelHost.opened
      centerOnBar: false
      focusTarget: keyboardPanel.loadedContent
      contentWidth: keyboardPanel.fittedContentWidth(Style.space(460))
      contentHeight: keyboardPanel.fittedContentHeight(keyboardPanel.loadedContentHeight, Style.space(520))

      content: PanelKeyCatcher {
        id: keyCatcher
        implicitHeight: panelColumn.implicitHeight

        onCloseRequested: root.close()
        onMoveRequested: function(dx, dy) {
          if (dx !== 0) root.stepTab(dx)
        }
        onTabRequested: function(direction) {
          root.stepTab(direction)
        }

        Column {
          id: panelColumn
          width: parent.width
          spacing: Style.space(10)

          Row {
            id: tabBar
            width: parent.width
            spacing: Style.space(6)

            Repeater {
              model: [
                {
                  index: 0,
                  label: root.effectivePendingCount > 0
                    ? translations.t("tab.pending") + " (" + Commons.I18n.formatNumber(root.effectivePendingCount) + ")"
                    : translations.t("tab.pending")
                },
                { index: 1, label: translations.t("tab.vms") },
                { index: 2, label: translations.t("tab.muted") },
                { index: 3, label: translations.t("tab.allowed") }
              ]

              Button {
                required property var modelData
                text: modelData.label
                selected: root.activeTab === modelData.index
                foreground: root.popupForeground
                fontFamily: root.contentFontFamily
                fontSize: Style.font.bodySmall
                onClicked: root.activeTab = modelData.index
              }
            }
          }

          PanelSeparator {
            foreground: root.popupForeground
          }

          Item {
            id: tabStack
            width: parent.width
            implicitHeight: root.activeTab === 0 ? pendingTab.implicitHeight
              : root.activeTab === 1 ? vmsTab.implicitHeight
              : root.activeTab === 2 ? mutedTab.implicitHeight
              : allowedTab.implicitHeight
            height: implicitHeight

            PendingTab {
              id: pendingTab
              visible: root.activeTab === 0
              width: parent.width
              netService: root.netService
              strings: translations
              pendingRequests: root.effectivePendingRequests
              foreground: root.popupForeground
              fontFamily: root.contentFontFamily
            }

            VmsTab {
              id: vmsTab
              visible: root.activeTab === 1
              width: parent.width
              netService: root.netService
              strings: translations
              foreground: root.popupForeground
              fontFamily: root.contentFontFamily
            }

            MutedTab {
              id: mutedTab
              visible: root.activeTab === 2
              width: parent.width
              netService: root.netService
              strings: translations
              foreground: root.popupForeground
              fontFamily: root.contentFontFamily
            }

            AllowedTab {
              id: allowedTab
              visible: root.activeTab === 3
              width: parent.width
              netService: root.netService
              strings: translations
              allowedRules: root.netService && Array.isArray(root.netService.allowedRules) ? root.netService.allowedRules : []
              foreground: root.popupForeground
              fontFamily: root.contentFontFamily
            }
          }
        }
      }
    }
  }
}
