import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SNAPSHOT = ROOT / 'tests/fixtures/mobile-policy.html'


class MobilePolicyTest(unittest.TestCase):
    def check_policy(self, *pages):
        return subprocess.run(
            [sys.executable, '-B', ROOT / 'scripts/check_mobile_policy.py', *pages],
            check=False, capture_output=True, text=True,
        )

    def test_bundled_policy_matches_site_snapshot(self):
        result = self.check_policy(SNAPSHOT)
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_only_the_policy_matters_and_inline_text_survives(self):
        page = SNAPSHOT.read_text(encoding='utf-8')
        page = page.replace('All privacy policies', 'Other navigation')
        page = page.replace('Coddy Project', 'Coddy\n  Project').replace("'", '&#39;')
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / 'rewrapped.html'
            path.write_text(page, encoding='utf-8')
            result = self.check_policy(path)
            self.assertEqual(result.returncode, 0, result.stderr)

    def test_drift_in_either_page_shows_the_changed_block(self):
        page = SNAPSHOT.read_text(encoding='utf-8')
        date = re.search(r'<time [^>]+>([^<]+)</time>', page)[1]
        with tempfile.TemporaryDirectory() as folder:
            mirror = Path(folder) / 'mirror.html'
            for old, new in (
                ('Privacy policy for Coddy Mobile', 'Privacy policy for another app'),
                ('Connecting a provider', 'Connecting a server'),
                (date, 'unpublished date'),
                ('Keep passwords', 'Send passwords'),
                ('github-general-privacy-statement', 'wrong-destination'),
            ):
                mirror.write_text(page.replace(old, new), encoding='utf-8')
                for pages in ((SNAPSHOT, mirror), (mirror, SNAPSHOT)):
                    with self.subTest(change=new, first=pages[0].name):
                        result = self.check_policy(*pages)
                        self.assertEqual(result.returncode, 1, result.stderr)
                        for part in ('--- ', '+++ ', 'mirror.html', old, new):
                            self.assertIn(part, result.stderr)

    def assert_invalid_page(self, page, detail):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / 'invalid.html'
            path.write_text(page, encoding='utf-8')
            result = self.check_policy(path)
            self.assertEqual(result.returncode, 1, result.stderr)
            self.assertIn('invalid.html', result.stderr)
            self.assertIn(detail, result.stderr)
            self.assertNotIn('Traceback', result.stderr)

    def test_links_keep_their_destinations_and_clickable_labels(self):
        page = SNAPSHOT.read_text(encoding='utf-8')
        label = 'contact the Coddy Mobile maintainers on GitHub'
        url = 'https://github.com/coddy-project/coddy-mobile/issues'
        link = f'<a href="{url}">{label}</a>'
        for replacement in (f'{label} ({url})', f'{label}<a href="{url}"></a>',
                            f'{label[:-6]}<a href="{url}">GitHub</a>'):
            with self.subTest(replacement=replacement):
                self.assert_invalid_page(page.replace(link, replacement), url)

    def test_update_metadata_belongs_to_the_date(self):
        page = SNAPSHOT.read_text(encoding='utf-8')
        time = re.search(r'<time datetime="([^"]+)">([^<]+)</time>', page)
        self.assert_invalid_page(page.replace(time[1], 'wrong-date'), 'wrong-date')
        moved = page.replace(time[0], time[2]).replace('Keep passwords', time[0].replace(time[2], 'Keep passwords'), 1)
        self.assert_invalid_page(moved, 'time')

    def test_hidden_or_unrecognized_content_fails_closed(self):
        page = SNAPSHOT.read_text(encoding='utf-8')
        for old, new, detail in (
            ('<main>', '<main hidden>', 'hidden'),
            ('<p>', '<p hidden>', 'hidden'),
            ('</main>', '<aside>More terms</aside></main>', 'aside'),
            ('</main>', '', 'main'),
            ('<main>', '<div>', 'main'),
        ):
            with self.subTest(change=new):
                self.assert_invalid_page(page.replace(old, new, 1), detail)
