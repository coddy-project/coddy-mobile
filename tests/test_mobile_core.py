import os
import subprocess
import tempfile
import unittest
from pathlib import Path


class MobileCoreTest(unittest.TestCase):
    def test_smoke_uses_the_prototype_pin_without_overriding_explicit_revisions(self):
        script = Path(__file__).resolve().parents[1] / 'stage.sh'

        def revision(profile='stock', smoke='0', sha=''):
            env = dict(os.environ, CODDY_MOBILE_TARGET=profile, SMOKE=smoke, CODDY_AGENT_SHA=sha)
            return subprocess.check_output([script, '--print-revision'], env=env, text=True).strip()

        prototype = revision('prototype')
        self.assertNotEqual(prototype, revision())
        self.assertEqual(revision(smoke='1'), prototype)
        for profile in ('stock', 'prototype'):
            self.assertEqual(revision(profile, sha='a' * 40), 'a' * 40)

    def test_device_and_simulator_use_the_same_server_as_android(self):
        root = Path(__file__).resolve().parents[1]
        stage = Path(self.enterContext(tempfile.TemporaryDirectory()))
        stock = stage / 'cmd/coddy/stock.go'
        stock.parent.mkdir(parents=True)
        stock.touch()
        strict = stock.with_name('provider_transport_strict.go')
        strict.touch()
        (stage / 'sdk/providertransport').mkdir(parents=True)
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
        test = [root / 'build-core.sh', 'test']
        missing = subprocess.run(test, env=env, capture_output=True)
        self.assertNotEqual(missing.returncode, 0, 'old stage without transport tests was accepted')
        strict.with_name('provider_transport_test.go').touch()
        subprocess.run(test, env=env, check=True)
        strict.unlink()
        self.assertNotEqual(subprocess.run(test, env=env, capture_output=True).returncode, 0)
        result = subprocess.run([root / 'build-core.sh', 'android'], env=env, capture_output=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b'require the provider transport policy', result.stderr)
        stock.unlink()
        for target in ('android', 'iphoneos', 'iphonesimulator'):
            result = subprocess.run([root / 'build-core.sh', target], env=env, capture_output=True)
            self.assertNotEqual(result.returncode, 0, target)

    def test_android_issue_policy(self):
        root = Path(__file__).resolve().parents[1]
        classes = self.enterContext(tempfile.TemporaryDirectory())
        subprocess.run(['java', '-m', 'jdk.compiler/com.sun.tools.javac.Main', '-d', classes,
                        root / 'android/src/dev/coddy/mobile/IssuePolicy.java',
                        root / 'tests/IssuePolicyTest.java'], check=True)
        subprocess.run(['java', '-cp', classes, 'dev.coddy.mobile.IssuePolicyTest'], check=True)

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
