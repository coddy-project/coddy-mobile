import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'scripts'))
import release


class ReleaseTest(unittest.TestCase):
    def test_versions_preserve_order(self):
        tags = ['1.5.9', '1.5.34', '1.5.1000', '1.6.0', '2.0.0']
        codes = [release.version_code(t) for t in tags]
        self.assertEqual(codes, sorted(set(codes)))
        self.assertEqual(codes[1], 10050034)

    def test_invalid_input_never_reaches_git(self):
        for tag in ('01.2.3', 'v1.2.3', '1.2.3-rc', '1.2.3\n', '0.0.0', '1.1000.0',
                    '1.2.10000', '9999.1.2', '1.2.3;exit', '../main'):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                release.version_code(tag)

    def test_partial_release_only_builds_missing_platform(self):
        android = release.filenames('android', '1.5.35')
        self.assertTrue(any(f.endswith('.aab') for f in android))
        self.assertTrue(any(f.endswith('.apk') for f in android))
        files = set(android.values())
        self.assertEqual(release.pending('1.5.35', files), ['ios'])
        files.update(release.filenames('ios', '1.5.35').values())
        self.assertEqual(release.pending('1.5.35', files), [])

    def test_tag_cannot_move_to_new_agent(self):
        sha = 'a' * 40
        release.check_binding('Coddy Agent 1.5.35 ' + sha, '1.5.35', sha)
        with self.assertRaises(ValueError):
            release.check_binding('Coddy Agent 1.5.35 ' + sha, '1.5.35', 'b' * 40)


class PublishTest(unittest.TestCase):
    def setUp(self):
        import os
        import tempfile
        from unittest.mock import patch

        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.addCleanup(os.chdir, Path.cwd())
        os.chdir(tmp.name)
        self.published = {}
        self.tag = '1.5.35'
        self.names = release.filenames('android', self.tag)
        self.enterContext(patch.object(release, 'assets', side_effect=self.assets))
        self.enterContext(patch.object(release, 'run', side_effect=self.upload))
        src = Path('artifact')
        src.mkdir()
        for name in self.names:
            (src / name).write_text(name)
        (src / 'provenance.txt').write_text(
            f'agent_sha=core\nmobile_sha=app\nplatform=android\nrelease_tag={self.tag}\n')

    def upload(self, *args):
        self.assertEqual(args[:4], ('gh', 'release', 'upload', self.tag))
        path = Path(args[4])
        self.assertNotIn(path.name, self.published)
        self.published[path.name] = path.read_bytes()

    def assets(self, tag):
        self.assertEqual(tag, self.tag)
        return {k: 'sha256:' + release.hashlib.sha256(v).hexdigest() for k, v in self.published.items()}

    def test_resume_after_apk(self):
        apk = self.names['coddy-unsigned.apk']
        self.published[apk] = b'first build'
        release.publish(self.tag, 'android', 'app', 'core')
        self.assertEqual(set(self.published), set(self.names.values()))
        manifest = self.published[self.names['SHA256SUMS']].decode()
        self.assertIn(release.hashlib.sha256(b'first build').hexdigest() + '  ' + apk, manifest)

    def test_mismatched_artifact(self):
        with self.assertRaises(ValueError):
            release.publish(self.tag, 'android', 'other', 'core')
        self.assertFalse(self.published)
