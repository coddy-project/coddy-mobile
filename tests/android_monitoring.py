"""Check notifications with an English stock APK on a disposable API 33+ emulator."""
import argparse
import re
import subprocess
import time
import xml.etree.ElementTree as ET

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('serial')
parser.add_argument('--active', choices=['deny', 'allow', 'stop', 'notification'],
                    help='Test a long synthetic turn already visible in Coddy')
args = parser.parse_args()
if not re.fullmatch('emulator-[0-9]+', args.serial):
    parser.error('Use a disposable emulator')
package = 'dev.coddy.mobile'


def adb(*command):
    return subprocess.check_output(['adb', '-s', args.serial, *command], timeout=45)


def find(label, *, tap=False, permission=False, notification=False):
    deadline = time.monotonic() + (180 if not args.active else 60)
    while time.monotonic() < deadline:
        data = adb('exec-out', 'uiautomator', 'dump', '/dev/tty')
        if b'</hierarchy>' not in data:
            time.sleep(0.5)
            continue
        tree = ET.fromstring(data.split(b'</hierarchy>')[0] + b'</hierarchy>')
        if notification:
            cards = [n for n in tree.iter('node') if n.get('resource-id') == 'android:id/status_bar_latest_event_content'
                     and any(item.get('resource-id') == 'android:id/app_name_text' and item.get('text') == 'Coddy'
                             for item in n.iter('node'))
                     and any('Monitoring agent activity' in item.get('text', '') for item in n.iter('node'))]
            if len(cards) != 1:
                time.sleep(0.5)
                continue
            tree = cards[0]
        if permission and not any('coddy' in n.get('text', '').lower() and 'notification' in n.get('text', '').lower()
                                  for n in tree.iter('node')):
            time.sleep(0.5)
            continue
        for node in tree.iter('node'):
            owner = node.get('package', '')
            system = owner in ('com.android.permissioncontroller', 'com.google.android.permissioncontroller')
            if system and not permission:
                raise AssertionError('Unexpected system permission request')
            if notification:
                if owner != 'com.android.systemui' or node.get('resource-id') != 'android:id/action0':
                    continue
            elif not (system if permission else owner == package):
                continue
            if node.get('text', '').casefold().replace('’', "'") != label.casefold():
                continue
            if tap:
                if node.get('enabled') != 'true' or node.get('class') != 'android.widget.Button':
                    continue
                left, top, right, bottom = map(int, re.findall(r'\d+', node.get('bounds')))
                adb('shell', 'input', 'tap', str((left + right) // 2), str((top + bottom) // 2))
            return
        time.sleep(0.5)
    raise AssertionError('Missing ' + label)


def service(expected):
    deadline = time.monotonic() + 20
    while time.monotonic() < deadline:
        output = adb('shell', 'dumpsys', 'activity', 'services', package + '/.TurnService')
        running = re.search(rb'ServiceRecord\{[^}]*dev\.coddy\.mobile/\.TurnService\b', output)
        if expected and running and b'isForeground=true' in output:
            return
        if not expected and not running:
            return
        time.sleep(0.5)
    raise AssertionError('Unexpected TurnService state')


if int(adb('shell', 'getprop', 'ro.build.version.sdk')) < 33:
    parser.error('Requires API 33+')
if adb('shell', 'getprop', 'ro.hardware').strip() not in (b'ranchu', b'goldfish'):
    parser.error('Use a disposable emulator')
granted = b'android.permission.POST_NOTIFICATIONS: granted=true' in adb('shell', 'dumpsys', 'package', package)
if granted != (args.active in ('stop', 'notification')):
    parser.error('Only --active stop and notification expect notifications already enabled')
if not args.active:
    adb('shell', 'am', 'start', '-W', '-n', package + '/.MainActivity')
    find('Credential storage')
    find('Session only', tap=True)
    find('Share data with your AI provider?')
    service(False)
else:
    find('Monitor in background', tap=True)
    service(False)
    find('Start monitoring', tap=True)
    if args.active == 'deny':
        find("Don't allow", tap=True, permission=True)
        find('Notification settings')
        service(False)
    else:
        if not granted:
            find('Allow', tap=True, permission=True)
        find('Stop monitoring')
        service(True)
        if args.active == 'notification':
            adb('shell', 'input', 'keyevent', 'KEYCODE_HOME')
            adb('shell', 'cmd', 'statusbar', 'expand-notifications')
            try:
                find('Stop monitoring', tap=True, notification=True)
                service(False)
            finally:
                adb('shell', 'cmd', 'statusbar', 'collapse')
            adb('shell', 'am', 'start', '-W', '-f', '0x24000000', '-n', package + '/.MainActivity')
        else:
            find('Stop monitoring', tap=True)
        find('Monitor in background')
        time.sleep(3)
        service(False)
print('PASS', args.active or 'launch')
