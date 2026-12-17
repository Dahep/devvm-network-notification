import QtQuick
import QtQuick.Layouts
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "TabHelpers.js" as TabHelpers

TabCardList {
  id: root

  property var netService: null
  property var strings: null
  property var pendingRequests: []

  readonly property var formatLocale: Qt.locale(Commons.I18n.formatLocale)

  model: root.pendingRequests
  emptyTitle: root.tr("pending.empty.title")
  emptyBody: root.tr("pending.empty.body")

  function tr(key) {
    return root.strings ? root.strings.t(key) : key
  }

  function trn(key, count) {
    return root.strings ? root.strings.tn(key, count) : key
  }

  delegate: RowCard {
    id: rowCard
    required property var modelData

    readonly property string vmId: TabHelpers.vmIdFor(modelData)
    readonly property string vmLabel: TabHelpers.vmDisplayFor(modelData)
    readonly property string targetText: modelData && modelData.target ? String(modelData.target) : ""
    readonly property int hits: modelData && typeof modelData.hitCount === "number" ? modelData.hitCount : 1
    readonly property string seenText: TabHelpers.formatTimestamp(root.formatLocale, modelData ? modelData.lastSeen : "")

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

        RowLayout {
          width: parent.width
          spacing: Style.space(6)

          Text {
            Layout.alignment: Qt.AlignVCenter
            textFormat: Text.PlainText
            text: root.trn("pending.hits", rowCard.hits).arg(Commons.I18n.formatNumber(rowCard.hits))
            color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.65)
            font.family: root.fontFamily
            font.pixelSize: Style.font.caption
          }

          Text {
            Layout.alignment: Qt.AlignVCenter
            visible: rowCard.seenText !== ""
            textFormat: Text.PlainText
            text: "·"
            color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.45)
            font.family: root.fontFamily
            font.pixelSize: Style.font.caption
          }

          Text {
            Layout.alignment: Qt.AlignVCenter
            Layout.fillWidth: true
            elide: Text.ElideRight
            visible: rowCard.seenText !== ""
            textFormat: Text.PlainText
            text: rowCard.seenText
            color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.65)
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
          text: root.tr("pending.allow")
          bordered: true
          foreground: root.foreground
          fontFamily: root.fontFamily
          fontSize: Style.font.bodySmall
          onClicked: {
            if (root.netService && typeof root.netService.allowRequest === "function") {
              root.netService.allowRequest(rowCard.vmId, rowCard.targetText)
            }
          }
        }

        Button {
          text: root.tr("pending.mute")
          bordered: true
          foreground: root.foreground
          fontFamily: root.fontFamily
          fontSize: Style.font.bodySmall
          onClicked: {
            if (root.netService && typeof root.netService.muteRequest === "function") {
              root.netService.muteRequest(rowCard.vmId, rowCard.targetText)
            }
          }
        }
      }
    }
  }
}
