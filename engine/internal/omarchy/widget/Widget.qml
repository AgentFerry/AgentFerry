import QtQuick
import Quickshell
import qs.Commons
import qs.Ui

// agentferry's icon in Omarchy's bar, put there by agentferry (Settings → Bar icon).
// A click drops down its panel under the bar, where the click was; a right
// click opens its window. agentferry is started if it isn't running.
BarWidget {
  id: root
  moduleName: "agentferry.agentferry"

  // written in by agentferry when it puts the widget here
  readonly property string agentferry: "__AGENTFERRY__"

  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  BarIconButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: String.fromCodePoint(0xf15c6) // nf-md-bird
    tooltipText: "agentferry"
    onPressed: function(b) {
      Quickshell.execDetached(b === Qt.RightButton ? [root.agentferry, "app"] : [root.agentferry, "panel"])
    }
  }
}
