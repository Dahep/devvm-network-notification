import QtQuick
import qs.Commons
import qs.Commons as Commons

Item {
  id: root

  property var netService: null
  property var strings: null
  property color foreground: Commons.Color.popups.text
  property string fontFamily: Style.font.family

  implicitWidth: Style.space(420)
  implicitHeight: placeholderColumn.implicitHeight

  Column {
    id: placeholderColumn
    width: parent.width
    padding: Style.space(24)
    spacing: Style.space(6)

    Text {
      anchors.horizontalCenter: parent.horizontalCenter
      textFormat: Text.PlainText
      text: root.strings ? root.strings.t("tab.allowed") : "Allowed"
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
      text: root.strings ? root.strings.t("tab.placeholder.allowed") : "Allowed rules will be managed here."
      color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.68)
      font.family: root.fontFamily
      font.pixelSize: Style.font.bodySmall
    }
  }
}
