import os
import subprocess
import tempfile
import unittest
from pathlib import Path


class MobileCoreTest(unittest.TestCase):
    def test_device_and_simulator_use_the_same_server_as_android(self):
        root = Path(__file__).resolve().parents[1]
        stage = Path(self.enterContext(tempfile.TemporaryDirectory()))
        stock = stage / 'cmd/coddy/stock.go'
        stock.parent.mkdir(parents=True)
        stock.touch()
        for name, body in [('go', 'if [ "$1" = build ]; then echo "$@"; fi'), ('xcrun', 'echo /mock-sdk')]:
            cmd = stage / name
            cmd.write_text('#!/bin/sh\n' + body + '\n')
            cmd.chmod(0o755)
        env = dict(os.environ, PATH=f"{stage}:{os.environ['PATH']}", SOURCE=str(stage), SMOKE='0')
        flags = set()
        for target in ('android', 'iphoneos', 'iphonesimulator'):
            build = [root / 'build-core.sh', target]
            calls = subprocess.check_output(build, env=env, text=True).splitlines()
            self.assertEqual(len(calls), 2 if target == 'android' else 1)
            for call in calls:
                self.assertEqual(call.split()[-1], './cmd/coddy')
                flags.add(next(a for a in call.split() if a.startswith('-tags=')))
        self.assertEqual(len(flags), 1)
        stock.unlink()
        for target in ('android', 'iphoneos', 'iphonesimulator'):
            result = subprocess.run([root / 'build-core.sh', target], env=env, capture_output=True)
            self.assertNotEqual(result.returncode, 0, target)

    def test_android_remote_policy(self):
        root = Path(__file__).resolve().parents[1]
        classes = self.enterContext(tempfile.TemporaryDirectory())
        subprocess.run(['java', '-m', 'jdk.compiler/com.sun.tools.javac.Main', '-d', classes,
                        root / 'android/src/dev/coddy/mobile/RemotePolicy.java',
                        root / 'tests/RemotePolicyTest.java'], check=True)
        subprocess.run(['java', '-cp', classes, 'dev.coddy.mobile.RemotePolicyTest'], check=True)

    def test_android_remote_attention(self):
        root = Path(__file__).resolve().parents[1]
        classes = self.enterContext(tempfile.TemporaryDirectory())
        subprocess.run(['java', '-m', 'jdk.compiler/com.sun.tools.javac.Main', '-d', classes,
                        root / 'android/src/dev/coddy/mobile/RemotePolicy.java',
                        root / 'android/src/dev/coddy/mobile/RemoteAttention.java',
                        root / 'android/src/dev/coddy/mobile/TurnOwnership.java',
                        root / 'tests/RemoteAttentionTest.java',
                        root / 'tests/TurnOwnershipTest.java'], check=True)
        subprocess.run(['java', '-cp', classes, 'dev.coddy.mobile.RemoteAttentionTest'], check=True)
        subprocess.run(['java', '-cp', classes, 'dev.coddy.mobile.TurnOwnershipTest'], check=True)
