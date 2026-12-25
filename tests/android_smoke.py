"""Run against an explicitly selected emulator with a freshly installed APK."""
import argparse
from pathlib import Path
import re
import subprocess
import time
import xml.etree.ElementTree as ET

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('serial')
parser.add_argument('--issues', action='store_true', help='Open GitHub online without signing in or posting')
args = parser.parse_args()
if not re.fullmatch('emulator-[0-9]+', args.serial):
    parser.error('Use a disposable emulator')
package = 'dev.coddy.mobile'
out = Path(__file__).resolve().parents[1] / 'build' / 'smoke'
out.mkdir(parents=True, exist_ok=True)


def adb(*command):
    return subprocess.check_output(['adb', '-s', args.serial, *command], timeout=25)


def launch():
    adb('shell', 'am', 'start', '-W', '-n', package + '/.MainActivity')


def screenshot(name):
    (out / (name + '.png')).write_bytes(adb('exec-out', 'screencap', '-p'))


def wait_for(label, field=False):
    deadline = time.monotonic() + 35
    while time.monotonic() < deadline:
        time.sleep(0.7)
        xml = adb('exec-out', 'uiautomator', 'dump', '/dev/tty')
        if b'</hierarchy>' not in xml:
            continue
        tree = ET.fromstring(xml.split(b'</hierarchy>')[0] + b'</hierarchy>')
        for node in tree.iter('node'):
            matches = label in node.get('text', '') or label in node.get('content-desc', '')
            if (node.get('class') == 'android.widget.EditText' if field else matches):
                return [int(n) for n in re.findall(r'\d+', node.get('bounds'))]
    screenshot('failure')
    raise RuntimeError(f'No visible {label!r}')



def tap(bounds):
    x1, y1, x2, y2 = bounds
    adb('shell', 'input', 'tap', str((x1+x2)//2), str((y1+y2)//2))


config = adb('shell', 'am', 'get-config').decode().splitlines()[0]
russian = re.search(r'(?:^|[- ])ru(?:-|$)', config) is not None
launch()
field = wait_for('composer', field=True)
screenshot('home')
tap(field)
time.sleep(1)
adb('shell', 'input', 'text', 'read%sREADME.md')
tap(wait_for('Отправить' if russian else 'Send'))
wait_for('без доступа к сети')
screenshot('read')

if args.issues:
    tap(wait_for('Ещё' if russian else 'More'))
    tap(wait_for('Настройки' if russian else 'Settings'))
    tap(wait_for('Сообщить об ошибке' if russian else 'Report a bug'))
    wait_for('видны всем' if russian else 'issues are public')
    screenshot('issue-warning')
    tap(wait_for('Открыть GitHub' if russian else 'Open GitHub'))
    wait_for('github.com')
    wait_for('Sign in')
    top = adb('shell', 'dumpsys', 'activity', 'activities').decode()
    if not any('ResumedActivity' in line and package + '/.IssueActivity' in line for line in top.splitlines()):
        raise RuntimeError('GitHub is not inside the report activity')
    tap(wait_for('Закрыть' if russian else 'Close'))
    tap(wait_for('Закрыть настройки' if russian else 'Close settings'))
    wait_for('без доступа к сети')
    xml = adb('exec-out', 'uiautomator', 'dump', '/dev/tty')
    if b'</hierarchy>' not in xml or ('Открыть GitHub' if russian else 'Open GitHub').encode() in xml:
        raise RuntimeError('Expected the chat without the GitHub warning')
    screenshot('issue-return')
    print('GitHub sign-in opened in Coddy and returned to the answer without posting')

adb('shell', 'am', 'force-stop', package)
launch()
tap(wait_for('История' if russian else 'History'))
tap(wait_for('read README.md'))
# The current session may already be selected behind the History sheet.
time.sleep(1)
xml = adb('exec-out', 'uiautomator', 'dump', '/dev/tty')
close_history = 'Закрыть историю' if russian else 'Close history'
if close_history.encode() in xml:
    tap(wait_for(close_history))
time.sleep(1)
wait_for('без доступа к сети')
screenshot('reopened')
print('Read and restore OK:', out)
