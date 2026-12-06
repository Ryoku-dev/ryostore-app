"""The Hub settings descriptor edits the preferences Ricelin reads from its settings file."""
import json
from pathlib import Path
import re
import unittest

ITEM = Path(__file__).resolve().parents[1]
FLAGS = (ITEM / "qml/Singletons/Flags.qml").read_text()
DESCRIPTOR = json.loads((ITEM / "data/settings/ricelin-settings.json").read_text())


def adapter(adapter_id):
    """name -> literal default of the JsonAdapter with this id."""
    start = FLAGS.index(f"id: {adapter_id}")
    body = FLAGS[start:FLAGS.index("}", start)]
    found = {}
    for kind, name, value in re.findall(r"property (bool|int|real|string) (\w+): (.+)", body):
        found[name] = json.loads(value.strip())
    return found


class SettingsContract(unittest.TestCase):
    def test_rows_edit_settings_file_preferences(self):
        prefs = adapter("prefs")
        for page in DESCRIPTOR["pages"]:
            for row in page["rows"]:
                self.assertIn(row["key"], prefs, row["id"])
                self.assertEqual(row["default"], prefs[row["key"]], row["id"])

    def test_preferences_read_the_item_settings_file(self):
        self.assertIn('"/ryoku/subshells/ricelin/settings.json"', FLAGS)
        self.assertEqual(DESCRIPTOR["store"], "item")

    def test_state_file_keeps_its_preference_copies(self):
        prefs, session = adapter("prefs"), adapter("session")
        for name, value in prefs.items():
            self.assertEqual(session.get(name), value, name)

    def test_legacy_copy_never_replaces_the_settings_file(self):
        script = FLAGS[FLAGS.index("id: migrate"):]
        self.assertIn('[ -e \\"$new\\" ] && exit 0', script)
        self.assertIn('ln \\"$tmp\\" \\"$new\\"', script)
        self.assertNotIn("ln -f", script)
        self.assertNotIn("rm -f \\\"$old", script)


if __name__ == "__main__":
    unittest.main()
