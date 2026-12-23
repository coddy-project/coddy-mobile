"""Read an issue body on stdin; never interpret terminal controls or markup."""
import re
import sys


def excerpt(body: str) -> str:
    match = re.fullmatch(r'Reason: ([a-z]+)\r?\nExcerpt UTF-8 hex: ([0-9a-f]{0,16000})\r?\n?', body)
    if not match:
        raise ValueError('Not a response report')
    text = bytes.fromhex(match[2]).decode('utf-8')
    return f'{match[1]}: {text!r}'


if __name__ == '__main__':
    try:
        print(excerpt(sys.stdin.read(17000)))
    except ValueError:
        sys.exit('Invalid response report. Check the original issue body.')
