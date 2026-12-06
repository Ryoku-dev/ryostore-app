import QtQuick
import QtQuick.Layouts
import Quickshell
import "../../"
import "../../reusables"
import "../../reusables/guide"

// Ryoku: the wallpaper preview, wallpaper folder and appearance (font, radius, blur)
// sections are Ryoku's and open from the "Desktop appearance" row; the colour themes
// list is upstream's (ThemePresetsSection), applying each theme through Ryoku.
ThemeTabState {
    id: themeTabRoot

    property real gridAvailableWidth: Math.max(0, scrollView.contentColumn.width - rootObj.s(24))
    property real tileWidth: Math.max(rootObj.s(80), (gridAvailableWidth - 3 * rootObj.s(10)) / 4)

    GuideScrollView {
        id: scrollView
        rootObj: themeTabRoot.rootObj

        SettingsBlob {
            Layout.fillWidth: true
            SettingsRow {
                rootObj: themeTabRoot.rootObj
                title: qsTr("Desktop appearance")
                description: qsTr("Wallpaper, fonts, colours and light or dark mode are chosen in Ryoku Settings.")
                ClickButton {
                    buttonText: qsTr("Open Appearance")
                    onClicked: Quickshell.execDetached(["ryoku-shell", "hub", "open", "style"])
                }
            }
        }

        ThemeChristmasRow { tab: themeTabRoot }

        ThemePresetsSection { tab: themeTabRoot }
    }
}
