import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

Item {
  id: root

  property var netService: null
  property var strings: null
  property var pendingRequests: []
  property color foreground: Commons.Color.popups.text
  property string fontFamily: Style.font.family

  readonly property var formatLocale: Qt.locale(Commons.I18n.formatLocale)
  readonly property bool isEmpty: !pendingRequests || pendingRequests.length === 0

  implicitWidth: Style.space(420)
  implicitHeight: isEmpty ? emptyState.implicitHeight : Math.min(listColumn.implicitHeight, Style.space(400))

  function tr(key) {
    return root.strings ? root.strings.t(key) : key
  }

  function trn(key, count) {
    return root.strings ? root.strings.tn(key, count) : key
  }

  function formatLastSeen(value) {
    if (!value) return ""
    var dt = new Date(value)
    if (isNaN(dt.getTime())) return String(value)
    return dt.toLocaleString(root.formatLocale, Locale.ShortFormat)
  }

  function vmDisplayFor(item) {
    if (!item) return ""
    return item.vmDisplayName || item.vmAlias || item.vmName || item.vm || ""
  }

  function vmIdFor(item) {
    if (!item) return ""
    return item.vmName || item.vm || ""
  }

  Column {
    id: emptyState
    visible: root.isEmpty
    width: parent.width
    padding: Style.space(24)
    spacing: Style.space(6)

    Text {
      anchors.horizontalCenter: parent.horizontalCenter
      textFormat: Text.PlainText
      text: "\u{F099D}"
      color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.45)
      font.family: root.fontFamily
      font.pixelSize: Style.font.title
    }

    Text {
      anchors.horizontalCenter: parent.horizontalCenter
      textFormat: Text.PlainText
      text: root.tr("pending.empty.title")
      color: root.foreground
      font.family: root.fontFamily
      font.pixelSize: Style.font.subtitle
      font.bold: true
    }

    Text {
      width: Math.max(Style.space(180), parent.width - Style.space(48))
      anchors.horizontalCenter: parent.horizontalCenter
      horizontalAlignment: Text.AlignHCenter
      wrapMode: Text.WordWrap
      textFormat: Text.PlainText
      text: root.tr("pending.empty.body")
      color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.68)
      font.family: root.fontFamily
      font.pixelSize: Style.font.bodySmall
    }
  }

  Flickable {
    id: scrollArea
    visible: !root.isEmpty
    anchors.fill: parent
    contentWidth: width
    contentHeight: listColumn.implicitHeight
    clip: true
    boundsBehavior: Flickable.StopAtBounds
    interactive: contentHeight > height

    Column {
      id: listColumn
      width: scrollArea.width
      spacing: Style.space(6)

      Repeater {
        model: root.pendingRequests

        BorderSurface {
          id: rowCard
          required property var modelData

          readonly property string vmId: root.vmIdFor(modelData)
          readonly property string vmLabel: root.vmDisplayFor(modelData)
          readonly property string targetText: modelData && modelData.target ? String(modelData.target) : ""
          readonly property int hits: modelData && typeof modelData.hitCount === "number" ? modelData.hitCount : 1
          readonly property string seenText: root.formatLastSeen(modelData ? modelData.lastSeen : "")

          width: listColumn.width
          implicitHeight: rowContent.implicitHeight + Style.space(16)
          height: implicitHeight
          radius: Style.cornerRadius
          color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.04)
          borderSpec: Border.controlSpec("normal", root.foreground, Commons.Color.accent)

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

              Row {
                width: parent.width
                spacing: Style.space(6)

                Text {
                  textFormat: Text.PlainText
                  text: root.trn("pending.hits", rowCard.hits).arg(Commons.I18n.formatNumber(rowCard.hits))
                  color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.65)
                  font.family: root.fontFamily
                  font.pixelSize: Style.font.caption
                }

                Text {
                  visible: rowCard.seenText !== ""
                  textFormat: Text.PlainText
                  text: "·"
                  color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.45)
                  font.family: root.fontFamily
                  font.pixelSize: Style.font.caption
                }

                Text {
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
    }
  }
}
