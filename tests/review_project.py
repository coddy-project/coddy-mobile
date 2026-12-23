"""Build the optional reviewer fixture from literals, never from workspace files."""
from pathlib import Path
from zipfile import ZipFile, ZipInfo


def main():
    target = Path(__file__).resolve().parents[1] / 'build' / 'reviewer-sample.zip'
    target.parent.mkdir(exist_ok=True)
    files = {
        'README.md': 'Format 60 seconds as 01:00 and 120 seconds as 02:00.\n',
        'timer.py': '''def clock(seconds):
    minutes = 0
    while seconds > 60:
        minutes += 1
        seconds -= 60
    return f"{minutes:02d}:{seconds:02d}"
''',
    }
    with ZipFile(target, 'w') as archive:
        for name, body in files.items():
            archive.writestr(ZipInfo(name), body)
    with ZipFile(target) as archive:
        if archive.testzip() or set(archive.namelist()) != set(files):
            raise RuntimeError('Invalid reviewer fixture')
    print(target)


if __name__ == '__main__':
    main()
