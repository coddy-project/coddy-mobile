"""Check a fresh non-SMOKE installation on a disposable Android 14+ emulator."""
import argparse
import re
import subprocess
import time
import xml.etree.ElementTree as ET

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('serial')
args = parser.parse_args()
if not re.fullmatch('emulator-[0-9]+', args.serial):
    parser.error('Use a disposable emulator')
package = 'dev.coddy.mobile'


def adb(*command):
    return subprocess.check_output(['adb', '-s', args.serial, *command], timeout=30)


def find(label, tap=False):
    deadline = time.monotonic() + 60
    while time.monotonic() < deadline:
        data = adb('exec-out', 'uiautomator', 'dump', '/dev/tty')
        if b'</hierarchy>' not in data:
            time.sleep(0.5)
            continue
        tree = ET.fromstring(data.split(b'</hierarchy>')[0] + b'</hierarchy>')
        for node in tree.iter('node'):
            text = node.get('text', '') or node.get('content-desc', '')
            if node.get('package') != package or label not in text:
                continue
            if tap:
                if text != label or node.get('class') != 'android.widget.Button':
                    continue
                x, y, right, bottom = map(int, re.findall(r'\d+', node.get('bounds')))
                adb('shell', 'input', 'tap', str((x + right) // 2), str((y + bottom) // 2))
            return
        time.sleep(0.5)
    raise RuntimeError(f'Missing {label!r}')


def launch():
    adb('shell', 'am', 'start', '-W', '-n', package + '/.MainActivity')


adb('shell', 'cmd', 'locale', 'set-app-locales', package, '--user', '0', '--locales', 'ru-RU')
launch()
find('Политика конфиденциальности (EN)', tap=True)
find('Privacy policy for Coddy Mobile')
find('Назад', tap=True)
find('Не сейчас', tap=True)
find('Локальные запросы к провайдеру отключены')
find('Условия передачи данных', tap=True)
find('Разрешить и продолжить', tap=True)
find('NeuralDeep')
adb('shell', 'am', 'force-stop', package)
launch()
find('NeuralDeep')
print('Offline policy, decline, opt-in and restart OK')
