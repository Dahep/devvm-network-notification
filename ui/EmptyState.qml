import QtQuick
import qs.Commons
import qs.Commons as Commons

Column {
  id: root

  property string icon: "\u{F099D}"
  property string title: ""
  property string body: ""
  property color foreground: Commons.Color.popups.text
  property string fontFamily: Style.font.family

  padding: Style.space(24)
  spacing: Style.space(6)

  Text {
    anchors.horizontalCenter: parent.horizontalCenter
    textFormat: Text.PlainText
    text: root.icon
    color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.45)
    font.family: root.fontFamily
    font.pixelSize: Style.font.title
  }

  Text {
    anchors.horizontalCenter: parent.horizontalCenter
    textFormat: Text.PlainText
    text: root.title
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
    text: root.body
    color: Qt.rgba(root.foreground.r, root.foreground.g, root.foreground.b, 0.68)
    font.family: root.fontFamily
    font.pixelSize: Style.font.bodySmall
  }
}
