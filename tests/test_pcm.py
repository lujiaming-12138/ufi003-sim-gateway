"""Check argument forwarding with a stub, without touching ALSA."""
import subprocess
import tempfile
import unittest
from pathlib import Path

SRC = Path(__file__).resolve().parents[1] / 'device' / 'pcm'


class WrapperTest(unittest.TestCase):
    def test_pcm(self):
        for cmd, device, extras in [
            ('arecord', '1', ['--period-size=320', '--buffer-size=2560']),
            ('aplay', '0', ['--period-size=800', '--buffer-size=6400', '--start-delay=400000']),
        ]:
            with self.subTest(cmd=cmd), tempfile.TemporaryDirectory() as tmp:
                stub = Path(tmp) / cmd
                stub.write_text('#!/bin/sh\nprintf "%s\\n" "$@"\n')
                stub.chmod(0o700)
                wrapper = (SRC / (cmd + '-voice')).read_text()
                old = '/usr/local/libexec/ufi-pcm/' + cmd
                self.assertEqual(wrapper.count(old), 1)
                script = wrapper.replace(old, '"$PCM_STUB"')

                def invoke(args):
                    return subprocess.check_output(
                        ['/bin/sh', '-c', script, cmd, *args],
                        env={'PCM_STUB': str(stub)}, text=True
                    ).splitlines()

                args = f'-q -D hw:nassimhubufi003,{device} -f S16_LE -r 16000 -c 1 -t raw'.split()
                self.assertEqual(invoke(args), extras + args)
                self.assertEqual(invoke(['file with spaces']), ['file with spaces'])
