import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

BorderSurface {
  id: card

  property color foreground: Commons.Color.popups.text
  property real contentHeight: 0

  width: parent ? parent.width : Style.space(420)
  implicitHeight: contentHeight + Style.space(16)
  height: implicitHeight
  radius: Style.cornerRadius
  color: Qt.rgba(foreground.r, foreground.g, foreground.b, 0.04)
  borderSpec: Border.controlSpec("normal", foreground, Commons.Color.accent)
}
