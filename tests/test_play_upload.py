import hashlib
import sys
import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'scripts'))
import play_upload as play


class PlayUploadTest(unittest.TestCase):
    def setUp(self):
        self.tag = '1.5.36'
        self.sha = 'a' * 40
        self.run_info = dict(path='.github/workflows/release.yaml', event='push',
                             head_sha=self.sha, head_branch=self.tag)
        self.tmp = Path(self.enterContext(tempfile.TemporaryDirectory()))

    def test_only_tagged_release_run(self):
        play.check_run(self.run_info, self.tag, self.sha)
        play.check_run({**self.run_info, 'event': 'workflow_dispatch', 'head_branch': 'main'},
                       self.tag, self.sha)
        for field, value in [('event', 'pull_request'), ('head_branch', 'main'),
                             ('head_sha', 'b' * 40), ('path', '.github/workflows/build.yaml')]:
            with self.subTest(field=field), self.assertRaises(ValueError):
                play.check_run({**self.run_info, field: value}, self.tag, self.sha)

    def test_bundle_must_match_published_digest(self):
        src = self.tmp / 'unsigned.aab'
        src.write_bytes(b'original')
        digest = 'sha256:' + hashlib.sha256(src.read_bytes()).hexdigest()
        play.verify_digest(src, digest)
        src.write_bytes(b'changed')
        with self.assertRaises(ValueError):
            play.verify_digest(src, digest)

    def test_signed_payload_must_be_identical(self):
        src, signed = self.tmp / 'source', self.tmp / 'signed'
        with ZipFile(src, 'w') as z:
            z.writestr('base/dex/classes.dex', b'original')
        for data in (b'original', b'changed'):
            with ZipFile(signed, 'w') as z:
                z.writestr('base/dex/classes.dex', data)
                z.writestr('META-INF/UPLOAD.RSA', b'signature')
            if data == b'original':
                play.check_payload(src, signed)
            else:
                with self.assertRaises(ValueError):
                    play.check_payload(src, signed)

    def test_reject_bad_manifest(self):
        xml = '<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="dev.coddy.mobile" android:versionCode="10050036" android:versionName="1.5.36"><application android:debuggable="false"/></manifest>'
        play.check_manifest(xml, self.tag)
        for bad in [xml.replace('false', 'true'), xml.replace('10050036', '1'),
                    xml.replace(self.tag, '1.5.35'), xml.replace('dev.coddy.mobile', 'other')]:
            with self.assertRaises(ValueError):
                play.check_manifest(bad, self.tag)
