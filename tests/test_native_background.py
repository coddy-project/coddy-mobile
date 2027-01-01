import plistlib
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


class BackgroundTest(unittest.TestCase):
    def test_plist_allows_only_the_explicit_turn_job(self):
        info = plistlib.loads((ROOT / 'ios/Info.plist').read_bytes())
        self.assertEqual(info['MinimumOSVersion'], '17.0')
        self.assertEqual(info.get('BGTaskSchedulerPermittedIdentifiers'),
                         [info['CFBundleIdentifier'] + '.turn.*'])
        self.assertNotIn('audio', info.get('UIBackgroundModes', []))

    @unittest.skipUnless(shutil.which('swiftc'), 'requires Swift')
    def test_native_task_lifecycle(self):
        with tempfile.TemporaryDirectory() as temp:
            binary = Path(temp) / 'turn'
            subprocess.run(['swiftc', '-parse-as-library', '-D', 'TEST_TASKS',
                            'ios/TurnContinuation.swift', 'tests/TurnContinuationTest.swift',
                            '-o', binary], cwd=ROOT, check=True)
            subprocess.run([binary], check=True, timeout=20)
