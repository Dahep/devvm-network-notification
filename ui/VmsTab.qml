import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

TabCardList {
  id: root

  property var netService: null
  property var strings: null

  model: netService && Array.isArray(netService.vms) ? netService.vms : []
  emptyTitle: root.tr("vms.empty.title")
  emptyBody: root.tr("vms.empty.body")

  function tr(key) {
    return root.strings ? root.strings.t(key) : key
  }

  delegate: RowCard {
    id: rowCard
    required property var modelData

    readonly property string vmName: modelData && modelData.name ? String(modelData.name) : ""
    readonly property string vmLabel: modelData && (modelData.displayName || modelData.name)
      ? String(modelData.displayName || modelData.name)
      : ""
    readonly property string netTier: modelData && modelData.net ? String(modelData.net) : ""
    readonly property string vmStatus: modelData && modelData.status ? String(modelData.status) : ""
    readonly property bool isAllowlist: netTier === "allowlist"
    readonly property bool isIgnored: !!(modelData && modelData.ignored)
    readonly property bool isRunning: vmStatus.toLowerCase() === "running"

    foreground: root.foreground
    contentHeight: rowContent.implicitHeight

    Item {
      id: rowContent
      anchors.fill: parent
      anchors.margins: Style.space(8)
      implicitHeight: Math.max(infoColumn.implicitHeight, actionsRow.implicitHeight)

      Column {
        id: infoColumn
        anchors.left: parent.left
        anchors.right: actionsRow.left
        anchors.rightMargin: Style.space(10)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Style.space(4)

        Text {
          width: parent.width
          textFormat: Text.PlainText
          elide: Text.ElideRight
          text: rowCard.vmLabel
          color: root.foreground
          font.family: root.fontFamily
          font.pixelSize: Style.font.body
          font.bold: true
        }

        Row {
          width: parent.width
          spacing: Style.space(6)

          Rectangle {
            id: tierBadge
            anchors.verticalCenter: parent.verticalCenter
            radius: Style.space(4)
            color: rowCard.isAllowlist
              ? Qt.rgba(Commons.Color.accent.r, Commons.Color.accent.g, Commons.Color.accent.b, 0.16)
              : Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.08)
            border.width: 1
            border.color: rowCard.isAllowlist
              ? Qt.rgba(Commons.Color.accent.r, Commons.Color.accent.g, Commons.Color.accent.b, 0.45)
              : Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.22)
            implicitWidth: tierText.implicitWidth + Style.space(10)
            implicitHeight: tierText.implicitHeight + Style.space(4)

            Text {
              id: tierText
              anchors.centerIn: parent
              textFormat: Text.PlainText
              text: rowCard.netTier
              color: rowCard.isAllowlist
                ? Commons.Color.accent
                : Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.78)
              font.family: root.fontFamily
              font.pixelSize: Style.font.caption
              font.bold: rowCard.isAllowlist
            }
          }

          Text {
            anchors.verticalCenter: parent.verticalCenter
            visible: rowCard.vmStatus !== ""
            textFormat: Text.PlainText
            text: rowCard.vmStatus
            color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.65)
            font.family: root.fontFamily
            font.pixelSize: Style.font.caption
          }

          Text {
            anchors.verticalCenter: parent.verticalCenter
            visible: rowCard.vmStatus !== ""
            textFormat: Text.PlainText
            text: "·"
            color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.45)
            font.family: root.fontFamily
            font.pixelSize: Style.font.caption
          }

          Text {
            anchors.verticalCenter: parent.verticalCenter
            textFormat: Text.PlainText
            text: rowCard.isAllowlist
              ? (rowCard.isIgnored ? root.tr("vms.state.ignored") : root.tr("vms.state.watched"))
              : root.tr("vms.notAllowlist")
            color: rowCard.isAllowlist && !rowCard.isIgnored
              ? Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.85)
              : Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.6)
            font.family: root.fontFamily
            font.pixelSize: Style.font.caption
          }
        }
      }

      Row {
        id: actionsRow
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        spacing: Style.space(6)

        Button {
          text: rowCard.isRunning ? root.tr("vms.action.stop") : root.tr("vms.action.start")
          bordered: true
          foreground: root.foreground
          fontFamily: root.fontFamily
          fontSize: Style.font.bodySmall
          onClicked: {
            if (!root.netService) return
            if (rowCard.isRunning) {
              if (typeof root.netService.stopVm === "function") {
                root.netService.stopVm(rowCard.vmName)
              }
            } else if (typeof root.netService.startVm === "function") {
              root.netService.startVm(rowCard.vmName)
            }
          }
        }

        Button {
          visible: rowCard.isAllowlist
          text: rowCard.isIgnored ? root.tr("vms.action.watch") : root.tr("vms.action.ignore")
          bordered: true
          selected: !rowCard.isIgnored
          foreground: root.foreground
          fontFamily: root.fontFamily
          fontSize: Style.font.bodySmall
          onClicked: {
            if (root.netService && typeof root.netService.setVmIgnored === "function") {
              root.netService.setVmIgnored(rowCard.vmName, !rowCard.isIgnored)
            }
          }
        }
      }
    }
  }
}
