import QtQuick 6.11
import Quickshell.Io
import Ryoku.Ui.Singletons
import nomarchy.Ui
import nomarchy.Commons
import "KeyboardLayoutModel.js" as KeyboardLayoutModel

BarWidget {
  id: root
  moduleName: "omarchy.keyboard-layout"

  // Short language code per layout description ("English (US)": "en"), read from
  // xkb's own table rather than maintained by hand.
  property var layoutBriefs: ({})
  readonly property string layoutFull: String(Wm.keyboardLayout || "")
  readonly property bool multipleLayouts: (Wm.keyboardLayouts || []).length > 1
  // The table is only needed once the widget shows a label, which a seat with
  // one layout never does, so it's read on first need.
  property bool briefsRequested: false
  readonly property bool needsBriefs: multipleLayouts
  onNeedsBriefsChanged: loadBriefs()

  function loadBriefs() {
    if (!needsBriefs || briefsRequested) return
    briefsRequested = true
    briefsProc.running = true
  }
  readonly property string layoutLabel: KeyboardLayoutModel.shortLabel(layoutFull, layoutBriefs)

  Component.onCompleted: loadBriefs()

  // The table only changes when xkb data is upgraded, so read it once, when
  // first needed, and leave it alone. The bar is built per monitor, so this
  // runs once per widget.
  // The exotic rulesets cover layouts like trans (IPA) that ship in the same xkb
  // package and set just as well, so load them or those labels lose their code.
  Process {
    id: briefsProc
    command: ["xkbcli", "list", "--load-exotic"]
    stdout: StdioCollector {
      waitForEnd: true
      onStreamFinished: root.layoutBriefs = KeyboardLayoutModel.layoutBriefs(text)
    }
  }

  // Ryoku: the layout comes from the Wm facade. Fcitx input-method switching
  // (InputMethodState) is left out: it needs upstream's indicator.py helper,
  // which this port does not ship.
  visible: KeyboardLayoutModel.showIndicator(layoutLabel, multipleLayouts, false)
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: root.layoutLabel
    fontSize: Style.font.caption
    horizontalMargin: 6
    tooltipText: root.layoutFull
    onPressed: function() { if (root.multipleLayouts) Wm.cycleKeyboardLayout() }
  }
}
