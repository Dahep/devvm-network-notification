import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "TabHelpers.js" as TabHelpers

TabCardList {
  id: root

  property var netService: null
  property var strings: null

  readonly property var formatLocale: Qt.locale(Commons.I18n.formatLocale)

  model: root.netService && Array.isArray(root.netService.muted)
    ? root.netService.muted
    : []
  emptyTitle: root.tr("muted.empty.title")
  emptyBody: root.tr("muted.empty.body")

  function tr(key) {
    return root.strings ? root.strings.t(key) : key
  }

  delegate: RowCard {
    id: rowCard
    required property var modelData

    readonly property string vmId: TabHelpers.vmIdFor(modelData)
    readonly property string vmLabel: TabHelpers.vmDisplayFor(modelData)
    readonly property string targetText: modelData && modelData.target ? String(modelData.target) : ""
    readonly property string mutedAtText: TabHelpers.formatTimestamp(root.formatLocale, modelData ? modelData.mutedAt : "")

    foreground: root.foreground
    contentHeight: rowContent.implicitHeight

    Item {
      id: rowContent
      anchors.fill: parent
      anchors.margins: Style.space(8)
      implicitHeight: Math.max(infoColumn.implicitHeight, unmuteButton.implicitHeight)

      Column {
        id: infoColumn
        anchors.left: parent.left
        anchors.right: unmuteButton.left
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

        Text {
          visible: rowCard.mutedAtText !== ""
          width: parent.width
          textFormat: Text.PlainText
          elide: Text.ElideRight
          text: rowCard.mutedAtText
          color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.65)
          font.family: root.fontFamily
          font.pixelSize: Style.font.caption
        }
      }

      Button {
        id: unmuteButton
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        text: root.tr("muted.unmute")
        bordered: true
        foreground: root.foreground
        fontFamily: root.fontFamily
        fontSize: Style.font.bodySmall
        onClicked: {
          if (root.netService && typeof root.netService.unmuteRequest === "function") {
            root.netService.unmuteRequest(rowCard.vmId, rowCard.targetText)
          }
        }
      }
    }
  }
}
