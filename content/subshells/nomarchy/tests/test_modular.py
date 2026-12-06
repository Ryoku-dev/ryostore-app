"""Nomarchy's package promises separate parts; native_check.py tests them."""
from pathlib import Path
import tomllib
import unittest

ITEM = Path(__file__).resolve().parents[1]

class ModularContract(unittest.TestCase):
    def test_only_real_parts_are_declared(self):
        metadata = tomllib.loads((ITEM / 'item.toml').read_text())
        shell = metadata['shell']
        self.assertTrue(shell.get('standaloneBar'))
        self.assertEqual(shell.get('barEntry'), 'qml/components/bar/nomarchy/Main.qml')
        self.assertNotEqual(shell['entry'], shell['barEntry'])
        self.assertEqual(shell['owns'], ['recording'])
        self.assertEqual(set(shell['subshellOwns']), {'notifications', 'osd'})
        self.assertEqual(shell['preset'], {'launcher': 'nomarchy'})
        self.assertNotIn('dock', metadata['provides'])

    def test_bar_uses_selected_launcher(self):
        source = (ITEM / 'qml/plugins/menu/BarWidget.qml').read_text()
        self.assertIn('requestSurfaceActive("launcher"', source)
        self.assertNotIn('omarchy-shell nomarchy toggle omarchy.menu', source)

    def test_network_uses_live_platform_signal(self):
        source = (ITEM / "qml/plugins/panels/network/Panel.qml").read_text()
        self.assertIn("RyokuNet.Network.level", source)
        self.assertNotIn("resetActiveApSignal()", source)

    def test_launcher_has_no_host_or_bar_dependency(self):
        source = (ITEM / 'qml/components/launcher/nomarchy/Main.qml').read_text()
        self.assertIn('function show(', source)
        self.assertIn('function hide(', source)
        self.assertIn('function stateDump(', source)
        self.assertNotIn('Host {', source)
        self.assertNotIn('barStyle', source)

if __name__ == '__main__': unittest.main()
