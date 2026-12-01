import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "TabHelpers.js" as TabHelpers

TabCardList {
  id: root

  property var netService: null
  property var strings: null
  property var allowedRules: []

  model: root.allowedRules
  emptyTitle: root.tr("allowed.empty.title")
  emptyBody: root.tr("allowed.empty.body")

  function tr(key) {
    return root.strings ? root.strings.t(key) : key
  }

  delegate: RowCard {
    id: rowCard
    required property var modelData

    readonly property string vmId: TabHelpers.vmIdFor(modelData)
    readonly property string vmLabel: TabHelpers.vmDisplayFor(modelData)
    readonly property string targetText: modelData && modelData.target ? String(modelData.target) : ""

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
        spacing: Style.space(2)

        Text {
          width: parent.width
          textFormat: Text.PlainText
          elide: Text.ElideRight
          text: rowCard.targetText
          color: root.foreground
          font.family: root.fontFamily
          font.pixelSize: Style.font.body
          font.bold: true
        }

        Text {
          width: parent.width
          textFormat: Text.PlainText
          elide: Text.ElideRight
          text: rowCard.vmLabel
          color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.8)
          font.family: root.fontFamily
          font.pixelSize: Style.font.bodySmall
        }
      }

      Row {
        id: actionsRow
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        spacing: Style.space(6)

        Button {
          text: root.tr("allowed.remove")
          bordered: true
          foreground: root.foreground
          fontFamily: root.fontFamily
          fontSize: Style.font.bodySmall
          onClicked: {
            if (root.netService && typeof root.netService.removeAllowedRule === "function") {
              root.netService.removeAllowedRule(rowCard.vmId, rowCard.targetText)
            }
          }
        }
      }
    }
  }
}
