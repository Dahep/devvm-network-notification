import QtQuick
import qs.Commons
import qs.Commons as Commons

Item {
  id: root

  property var model: []
  property string emptyIcon: "\u{F099D}"
  property string emptyTitle: ""
  property string emptyBody: ""
  property color foreground: Commons.Color.popups.text
  property string fontFamily: Style.font.family
  property Component delegate: null

  readonly property bool isEmpty: !model || model.length === 0

  implicitWidth: Style.space(420)
  implicitHeight: isEmpty ? emptyState.implicitHeight : Math.min(listColumn.implicitHeight, Style.space(400))

  EmptyState {
    id: emptyState
    visible: root.isEmpty
    width: parent.width
    icon: root.emptyIcon
    title: root.emptyTitle
    body: root.emptyBody
    foreground: root.foreground
    fontFamily: root.fontFamily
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
        model: root.model
        delegate: root.delegate
      }
    }
  }
}
