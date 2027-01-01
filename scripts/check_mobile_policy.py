"""Compare local copies of the website's mobile policy with the bundled text."""

import argparse
import re
import sys
from datetime import datetime
from difflib import unified_diff
from html.parser import HTMLParser
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BUNDLE = ROOT / 'mobile-ui/mobile-policy.txt'
SNAPSHOT = ROOT / 'tests/fixtures/mobile-policy.html'


def normalize(text):
    return ' '.join(text.split())


def bundled_blocks():
    # MobilePrivacy.tsx supplies the title and renders each blank-line block as h2 or p.
    blocks = BUNDLE.read_text(encoding='utf-8').strip().split('\n\n')
    date_line = normalize(blocks[0])
    updated = datetime.strptime(date_line, 'Last updated %d %B %Y').date()
    lines = ['h1 Privacy policy for Coddy Mobile', f'datetime {updated} {date_line.removeprefix("Last updated ")}']
    for block in blocks:
        heading = block.startswith('## ')
        lines.append(('h2 ' if heading else 'p ') + normalize(block.removeprefix('## ')))
        # Only parenthesized URLs denote links; the report URL is literal code.
        lines.extend('href ' + url for url in re.findall(r'\((https?://[^\s)]+)\)', block))
    return lines


class PolicyPage(HTMLParser):
    """Read only the policy in <main>. Never silently skip a new kind of content."""

    def __init__(self):
        super().__init__()
        self.stack = []
        self.blocks = []
        self.labels = []
        self.started = False
        self.updated = None

    def handle_starttag(self, tag, attrs):
        if (tag == 'main' or self.stack) and 'hidden' in dict(attrs):
            raise ValueError(f'hidden <{tag}> in policy')
        if tag == 'main':
            if self.started:
                raise ValueError('multiple <main> elements')
            self.started = True
        elif not self.stack:
            return
        elif self.stack[-1] == 'main' and tag in ('h1', 'h2', 'p'):
            self.parts = []
            self.links = []
        elif self.stack[-1] == 'p' and tag == 'a':
            targets = [value for name, value in attrs if name == 'href']
            if len(targets) != 1 or not targets[0] or any(c.isspace() for c in targets[0]):
                raise ValueError('missing or invalid policy link')
            self.links.append(targets[0])
            self.inline_start = len(self.parts)
        elif self.stack[-1] == 'p' and tag == 'time' and len(self.blocks) == 1 and self.updated is None:
            self.updated = dict(attrs).get('datetime')
            if not self.updated:
                raise ValueError('missing datetime on <time>')
            self.inline_start = len(self.parts)
        elif len(self.stack) < 2 or tag not in ('code', 'em', 'strong'):
            raise ValueError(f'unexpected <{tag}> inside <{self.stack[-1]}>')
        self.stack.append(tag)

    def handle_data(self, data):
        if len(self.stack) >= 2:
            self.parts.append(data)
        elif self.stack and data.strip():
            raise ValueError('text outside a policy block')

    def handle_endtag(self, tag):
        if not self.stack:
            return
        expected = self.stack.pop()
        if expected != tag:
            raise ValueError(f'expected </{expected}>, got </{tag}> in policy')
        if tag == 'a':
            label = normalize(''.join(self.parts[self.inline_start:]))
            if not label:
                raise ValueError(f'empty policy link to {self.links[-1]}')
            self.labels.append(f'link {label} ({self.links[-1]})')
            self.parts.append(f' ({self.links[-1]})')
        elif tag == 'time':
            self.updated += ' ' + normalize(''.join(self.parts[self.inline_start:]))
        elif tag in ('h1', 'h2', 'p'):
            self.blocks.append(f'{tag} ' + normalize(''.join(self.parts)))
            self.blocks.extend('href ' + url for url in self.links)

    def parse(self, path):
        self.feed(path.read_text(encoding='utf-8'))
        self.close()
        if not self.started or self.stack:
            raise ValueError('missing or incomplete <main>')
        self.blocks.insert(1, f'datetime {self.updated}')
        return self.blocks + self.labels


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('pages', nargs='+', type=Path, help='local HTML file')
    args = parser.parse_args()
    try:
        expected = bundled_blocks()
    except (OSError, ValueError) as error:
        parser.error(f'{BUNDLE}: {error}')
    # Plain text identifies each URL but not where its clickable label starts.
    snapshot = PolicyPage()
    try:
        snapshot.parse(SNAPSHOT)
    except (OSError, ValueError) as error:
        parser.error(f'{SNAPSHOT}: {error}')
    expected.extend(snapshot.labels)
    failed = False
    for path in args.pages:
        try:
            actual = PolicyPage().parse(path)
        except (OSError, ValueError) as error:
            print(f'{path}: {error}', file=sys.stderr)
            failed = True
            continue
        if actual != expected:
            failed = True
            for line in unified_diff(expected, actual, BUNDLE.name, str(path), n=1, lineterm=''):
                print(line, file=sys.stderr)
    return int(failed)


if __name__ == '__main__':
    sys.exit(main())
