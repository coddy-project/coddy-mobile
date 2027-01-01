import os
import subprocess
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


class ArchiveStagePin(unittest.TestCase):
    def test_explicit_ci_pin_keeps_the_same_compatibility_policy(self):
        # build.yaml resolves the pin first, then exports it as CODDY_AGENT_SHA.
        with tempfile.TemporaryDirectory() as tmp:
            fake = Path(tmp, 'git')
            fake.write_text('''#!/bin/sh
case "$3" in
    cat-file) echo commit ;;
    grep) exit 1 ;;
    archive) echo reached-extraction >&2; exit 97 ;;
    *) exit 98 ;;
esac
''')
            fake.chmod(0o700)
            env = dict(os.environ, PATH=tmp + os.pathsep + os.environ['PATH'], CODDY_AGENT=tmp, CODDY_MOBILE_TARGET='stock', SMOKE='0', CODDY_AGENT_SHA='')
            stage = Path(tmp, 'stage.sh')
            stage.write_text((ROOT / 'stage.sh').read_text())
            pin = subprocess.check_output(['bash', stage, '--print-revision'], env=env, text=True).strip()
            for revision in ['', pin, 'f' * 40]:
                env['CODDY_AGENT_SHA'] = revision
                result = subprocess.run(['bash', stage], env=env, capture_output=True, text=True)
                if revision and revision != pin:
                    self.assertNotIn('reached-extraction', result.stderr)
                else:
                    self.assertIn('reached-extraction', result.stderr)
                self.assertIn('lacks portable ZIP integration', result.stderr)
