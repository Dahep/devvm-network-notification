import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

BarWidget {
  id: root
  moduleName: "io.github.dahep.devvm-network"

  // Overrideable for offscreen preview verification (`--set previewPendingCount=3`)
  property int previewPendingCount: -1

  readonly property var netService:
    bar && bar.shell ? bar.shell.serviceFor("io.github.dahep.devvm-network") : null

  readonly property int effectivePendingCount:
    previewPendingCount >= 0
      ? previewPendingCount
      : (netService && typeof netService.pendingCount === "number" ? netService.pendingCount : 0)

  visible: true
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  Commons.Translations {
    id: strings
    directory: Qt.resolvedUrl("i18n")
  }

  BarIconButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: "\u{F099D}"
    labelText: root.effectivePendingCount > 0 && !(root.bar && root.bar.vertical)
      ? Commons.I18n.formatNumber(root.effectivePendingCount)
      : ""
    active: root.effectivePendingCount > 0
    tooltipText: root.effectivePendingCount > 0
      ? strings.tn("tooltip.pending", root.effectivePendingCount).arg(Commons.I18n.formatNumber(root.effectivePendingCount))
      : strings.t("tooltip.empty")
  }
}
