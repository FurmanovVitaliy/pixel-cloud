"""steam-config.py reads and writes the player's Steam config.vdf."""
import importlib.util
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location("steam_config", Path(__file__).resolve().parent.parent / "steam-config.py")
sc = importlib.util.module_from_spec(spec)
spec.loader.exec_module(sc)


class RoundTrip(unittest.TestCase):
    # Steam drops a config.vdf it cannot read, and the player's sign-in with it: what the script
    # writes back must read as what it read, backslashes and quotes included.
    def test_values_with_backslashes_and_quotes_survive(self):
        config = {
            "InstallConfigStore": {
                "Software": {
                    "Valve": {
                        "Steam": {
                            "BaseInstallFolder_1": "C:\\Games\\Steam",
                            "Name": 'say "hi"',
                            "Trailing": "end\\",
                        }
                    }
                }
            }
        }
        self.assertEqual(sc.parse(sc.dump(config)), config)

    def test_quote_escapes_what_tokens_unescapes(self):
        for text in ["plain", "a\\b", 'a"b', "\\\"", ""]:
            ((tok, is_str),) = list(sc.tokens(sc.quote(text)))
            self.assertTrue(is_str)
            self.assertEqual(tok, text)


if __name__ == "__main__":
    unittest.main()
