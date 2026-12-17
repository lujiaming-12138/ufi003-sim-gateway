import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'examples'))
from session_cache import login, NAMES

def reply(ok=True):
    return SimpleNamespace(status_code=200, cookies={k:'fixture' for k in NAMES},
                           json=lambda:dict(authenticated=ok, csrf_token='fixture'))

class CacheTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.folder = Path(directory.name)
        self.client = Mock()
        self.client.headers = {}
        self.client.post.return_value = reply()
        self.client.get.return_value = reply()

    def connect(self, origin='https://gateway.example'):
        return login(self.client, origin, 'test', 'fixture-password', self.folder)[1]

    def test_restart_uses_get(self):
        self.assertFalse(self.connect())
        self.assertTrue(self.connect())
        self.assertEqual(self.client.post.call_count,1)
        f=self.folder/'hub-session.json'
        self.assertEqual(f.stat().st_mode & 0o777,0o600)
        self.assertNotIn('fixture-password',f.read_text())

    def test_expiry(self):
        self.connect()
        self.client.get.return_value = reply(False)
        self.assertFalse(self.connect())
        self.assertEqual(self.client.post.call_count,2)

    def test_no_login_storm(self):
        self.connect()
        self.client.get.return_value.status_code=503
        with self.assertRaises(RuntimeError):
            self.connect()
        self.assertEqual(self.client.post.call_count,1)

    def test_origin_change(self):
        self.connect()
        self.assertFalse(self.connect('https://second.example'))
        self.client.get.assert_not_called()

    def test_requires_https(self):
        with self.assertRaises(ValueError):
            self.connect('http://gateway.example')
        self.client.post.assert_not_called()

if __name__=='__main__':
    unittest.main()
