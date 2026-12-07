"""Public modular boundaries; native behavior is exercised by native_check.py."""
from pathlib import Path
import tomllib
import unittest

ITEM = Path(__file__).resolve().parents[1]

class ModularContract(unittest.TestCase):
    def test_distinct_bar_and_full_entries(self):
        shell = tomllib.loads((ITEM / 'item.toml').read_text())['shell']
        self.assertTrue(shell.get('standaloneBar'))
        self.assertEqual(shell.get('barEntry'), 'qml/components/bar/iris/Main.qml')
        self.assertNotEqual(shell['entry'], shell['barEntry'])
        self.assertEqual(shell['preset'], {'dock': 'shima', 'launcher': 'spotlight'})
        self.assertIn('polkit', shell['subshellOwns'])
        self.assertNotIn('polkit', shell['owns'])

    def test_launcher_does_not_delegate_rendering_to_bar(self):
        source = (ITEM / 'qml/components/launcher/spotlight/Main.qml').read_text()
        self.assertNotIn('barStyle', source)
        self.assertNotIn('frameHosts', source)
        self.assertIn('StandaloneSurface', source)
        bar = (ITEM / 'qml/inir/modules/iris/bar/IrisBar.qml').read_text()
        self.assertNotIn('sourceComponent: IrisPalette', bar)
        self.assertIn('requestSurfaceActive("launcher"', bar)
        dock = (ITEM / 'qml/inir/modules/iris/dock/IrisDock.qml').read_text()
        self.assertNotIn('GlobalStates.searchOpen = !', dock)

    def test_icons_use_platform_fallback_resolution(self):
        source = (ITEM / "qml/inir/services/AppSearch.qml").read_text()
        self.assertIn("Ryoku.Icons.path(iconNameOrPath, fallback)", source)

    def test_global_style_is_the_only_appearance_owner(self):
        source = (ITEM / "qml/inir/modules/iris/style/IrisStyle.qml").read_text()
        self.assertIn("Ryoku.Theme.surface", source)
        self.assertIn("readonly property bool ryokuFrontend: true", source)

    def test_frame_music_uses_shared_audio_without_mpris_gate(self):
        pulse = (ITEM / "qml/inir/modules/iris/frame/IrisFramePulse.qml").read_text()
        self.assertNotIn("MprisController", pulse)
        self.assertIn("active: root.active", pulse)
        self.assertIn("cava.audioSignalActive", pulse)
        for band in ("lowLevel", "midLevel", "highLevel"):
            self.assertIn("root." + band + " = smooth", pulse)
        options = (ITEM / "qml/inir/modules/iris/settings/IrisOptions.qml").read_text()
        for choice in ('value:"theme"', 'value:"cava"', 'value:"custom"'):
            self.assertIn(choice, options)
        self.assertIn("iris.surround.musicCustomColour", options)

    def test_wave_and_frame_are_independently_hosted(self):
        host = (ITEM / "qml/inir/modules/iris/critical/ShellIrisCriticalPanels.qml").read_text()
        frame = (ITEM / "qml/inir/modules/iris/frame/IrisFrame.qml").read_text()
        self.assertIn('mode === "widget" || mode === "both"', host)
        self.assertIn('["frame", "both"].includes', frame)
        self.assertIn("mask: Region {}", host)
        self.assertIn("WlrKeyboardFocus.None", host)
        self.assertIn("OrganicEdgeWidget {", host)

    def test_original_widget_can_render_material_body(self):
        provider = (ITEM / "qml/components/desktopWidgets/inir/IrisFaceProvider.qml").read_text()
        widget = (ITEM / "qml/components/desktopWidgets/inir/Widget.qml").read_text()
        self.assertIn("!prov.ryokuStyle", provider)
        self.assertIn("!prov.widget.irisFaced", provider)
        self.assertIn("!adapter.renderMaterial", widget)

    def test_contribution_ids_stay_compatible(self):
        provides = tomllib.loads((ITEM / 'item.toml').read_text())['provides']
        self.assertEqual([x['id'] for x in provides['dock']], ['shima'])
        self.assertEqual([x['id'] for x in provides['launcher']], ['spotlight'])
        self.assertEqual([x['id'] for x in provides['desktopWidgets']], ['inir'])

    def test_independent_dock_paints_its_own_surface(self):
        source = (ITEM / 'qml/inir/modules/iris/dock/IrisDock.qml').read_text()
        self.assertIn('quiet: root.fieldBacked', source)
        self.assertIn('fieldBacked: root.fieldBacked', source)
        host = (ITEM / 'qml/inir/modules/iris/dock/IrisDockSurface.qml').read_text()
        self.assertIn('fieldBacked: RyokuRuntime.barActive', host)

if __name__ == '__main__': unittest.main()
