import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

Item {
  id: root

  property var netService: null
  property var strings: null
  property color foreground: Commons.Color.popups.text
  property string fontFamily: Style.font.family

  readonly property var vmsList: netService && Array.isArray(netService.vms) ? netService.vms : []
  readonly property bool isEmpty: !vmsList || vmsList.length === 0

  implicitWidth: Style.space(420)
  implicitHeight: isEmpty ? emptyState.implicitHeight : Math.min(listColumn.implicitHeight, Style.space(400))

  function tr(key) {
    return root.strings ? root.strings.t(key) : key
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
      text: root.tr("vms.empty.title")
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
      text: root.tr("vms.empty.body")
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
        model: root.vmsList

        BorderSurface {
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
              anchors.right: actionsRow.visible ? actionsRow.left : parent.right
              anchors.rightMargin: actionsRow.visible ? Style.space(10) : 0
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
              visible: rowCard.isAllowlist
              anchors.right: parent.right
              anchors.verticalCenter: parent.verticalCenter
              spacing: Style.space(6)

              Button {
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
    }
  }
}
