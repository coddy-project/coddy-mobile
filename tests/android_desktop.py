"""Exercise the Android ZIP picker on a disposable desktop emulator (API 33+)."""
import argparse
import re
import subprocess
import time
import xml.etree.ElementTree as ET

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('serial')
parser.add_argument('--prototype', action='store_true', help='Expect the legacy direct picker')
args = parser.parse_args()
if not re.fullmatch('emulator-[0-9]+', args.serial):
    parser.error('Use a disposable emulator')


def shell(*args_):
    return subprocess.check_output(['adb', '-s', args.serial, 'shell', *args_], timeout=30).decode()


def wait_for(predicate, description):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        xml = subprocess.check_output(['adb', '-s', args.serial, 'exec-out',
                                       'uiautomator', 'dump', '/dev/tty'], timeout=30).decode()
        if '</hierarchy>' in xml:
            tree = ET.fromstring(xml.split('</hierarchy>')[0] + '</hierarchy>')
            for node in tree.iter('node'):
                if predicate(node):
                    return node
        time.sleep(0.5)
    raise RuntimeError(f'No visible {description}')


def click(node):
    x, y, right, bottom = map(int, re.findall(r'\d+', node.get('bounds')))
    shell('input', 'mouse', 'tap', str((x + right) // 2), str((y + bottom) // 2))


def cancel_picker():
    if not args.prototype:
        click(wait_for(lambda n: n.get('class') == 'android.widget.Button'
                       and n.get('text') == 'ZIP archive: No file chosen', 'WebView ZIP chooser'))
    wait_for(lambda n: 'documentsui' in n.get('package', ''), 'system document picker')
    shell('input', 'keyevent', 'KEYCODE_BACK')
    if not args.prototype:
        shell('input', 'keyevent', 'KEYCODE_ESCAPE')
    wait_for(lambda n: 'desktop-draft' in n.get('text', ''), 'preserved draft')


shell('am', 'start', '-W', '-n', 'dev.coddy.mobile/.MainActivity')
click(wait_for(lambda n: n.get('class') == 'android.widget.EditText', 'composer'))
shell('input', 'text', 'desktop-draft')
shell('input', 'keycombination', 'KEYCODE_CTRL_LEFT', 'KEYCODE_O')
cancel_picker()
click(wait_for(lambda n: n.get('text') == 'Import ZIP', 'ZIP import button'))
cancel_picker()
print('Keyboard and mouse import, cancellation and draft retention OK')
