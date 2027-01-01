#!/usr/bin/env python3
"""Exercise the stock recovery UI on a fresh, disposable Android emulator."""

import argparse
import re
import subprocess
import time
import xml.etree.ElementTree as ET
from pathlib import Path


PACKAGE = 'dev.coddy.mobile'
LABELS = {
    'en': ('Credential storage', 'Session only', 'Coddy couldn’t open',
           'Troubleshooting details', 'Share details', 'Retry', 'Share data with your AI provider?'),
    'ru': ('Хранение ключей', 'Только на сеанс', 'Не удалось открыть Coddy',
           'Сведения для диагностики', 'Поделиться сведениями', 'Повторить',
           'Разрешить передачу данных ИИ-провайдеру?'),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('serial', help='A disposable, freshly installed emulator-* instance')
    parser.add_argument('--lang', choices=LABELS, default='en')
    parser.add_argument('--captures', type=Path, help='Optional sanitized PNG directory outside the checkout')
    args = parser.parse_args()
    if not re.fullmatch(r'emulator-[0-9]+', args.serial):
        parser.error('Use a disposable emulator')
    if args.captures:
        directory = args.captures.resolve()
        if any((path / '.git').exists() for path in (directory, *directory.parents)):
            parser.error('Keep captures outside any Git checkout')

    def adb(*command):
        return subprocess.check_output(['adb', '-s', args.serial, *command], timeout=30)

    def shell(*command):
        return adb('shell', *command).decode().strip()

    def capture(name):
        if args.captures:
            args.captures.mkdir(parents=True, exist_ok=True)
            (args.captures / f'{args.lang}-{name}.png').write_bytes(adb('exec-out', 'screencap', '-p'))

    def tap_node(node):
        x, y, right, bottom = map(int, re.findall(r'\d+', node.get('bounds', '')))
        if right <= x or bottom <= y:
            return False
        shell('input', 'tap', str((x + right) // 2), str((y + bottom) // 2))
        return True

    def wait_for(label, *, tap=False, scroll=False, package=PACKAGE, deny_notifications=False, rotation=None):
        deadline = time.monotonic() + 80
        while time.monotonic() < deadline:
            try:
                raw = adb('exec-out', 'uiautomator', 'dump', '/dev/tty')
                start, end = raw.index(b'<?xml'), raw.index(b'</hierarchy>')
                tree = ET.fromstring(raw[start:end + len(b'</hierarchy>')])
            except (ValueError, ET.ParseError, subprocess.CalledProcessError, subprocess.TimeoutExpired):
                time.sleep(0.5)
                continue
            if rotation is not None and tree.get('rotation') != rotation:
                time.sleep(0.5)
                continue
            for node in tree.iter('node'):
                if (deny_notifications and 'permissioncontroller' in node.get('package', '')
                        and node.get('resource-id', '').endswith(':id/permission_deny_button')):
                    if tap_node(node):
                        print('Denied the optional Android notification permission', flush=True)
                    break
                text = node.get('text') or node.get('content-desc') or ''
                if (package and node.get('package') != package) or label not in text:
                    continue
                if tap and (text != label or not node.get('class', '').endswith('Button') or not tap_node(node)):
                    continue
                return text
            if scroll:
                width, height = map(int, re.findall(r'(\d+)x(\d+)', shell('wm', 'size'))[-1])
                if tree.get('rotation') in ('1', '3'):
                    width, height = height, width
                shell('input', 'swipe', str(width // 2), str(height * 3 // 4), str(width // 2), str(height // 4), '450')
        raise AssertionError(f'Could not find {label!r} in the accessibility tree')

    if (shell('getprop', 'ro.kernel.qemu') != '1' and shell('getprop', 'ro.boot.qemu') != '1'
            or shell('getprop', 'ro.hardware') not in {'ranchu', 'goldfish'}
            or shell('am', 'get-current-user') != '0'):
        parser.error('The target must be an Android emulator with the primary user active')
    if int(shell('getprop', 'ro.build.version.sdk')) < 33:
        parser.error('This test requires Android 13 or later for per-app locales')
    # The fixture must not run against existing projects or persisted credentials.
    shell('run-as', PACKAGE, 'test', '!', '-e', 'files/coddy')
    shell('run-as', PACKAGE, 'test', '!', '-e', 'files/project')
    original_scale = shell('settings', 'get', 'system', 'font_scale')
    storage, session, failed, details, share, retry, consent = LABELS[args.lang]
    fault = False
    try:
        shell('cmd', 'locale', 'set-app-locales', PACKAGE, '--user', '0', '--locales',
              'ru-RU' if args.lang == 'ru' else 'en-US')
        shell('settings', 'put', 'system', 'font_scale', '2.0')
        shell('am', 'start', '-W', '-n', PACKAGE + '/.MainActivity')
        wait_for(storage)
        shell('wm', 'user-rotation', 'lock', '1')
        wait_for(storage, rotation='1')
        # run-as is used only on the local, debug-signed test image.
        shell('run-as', PACKAGE, 'touch', 'files/project')
        fault = True
        capture('storage-landscape')
        wait_for(session, tap=True, scroll=True)
        wait_for(failed)
        capture('startup-failure')
        shell('input', 'keyevent', 'KEYCODE_BACK')
        shell('am', 'start', '-W', '-n', PACKAGE + '/.MainActivity')
        wait_for(failed)
        wait_for(details, tap=True, scroll=True)
        report = wait_for('ANDROID_CORE_START')
        assert re.search(r'(?:[\da-f]{40}|unknown|неизвестно)', report)
        assert not any(private in report for private in ('http:', 'https:', '/data/', 'files/project', 'token='))
        capture('diagnostic-preview')
        shell('input', 'keyevent', 'KEYCODE_BACK')
        wait_for(failed)
        wait_for(details, tap=True, scroll=True)
        wait_for(share, tap=True, scroll=True)
        wait_for('ANDROID_CORE_START', package=None)
        shell('input', 'keyevent', 'KEYCODE_BACK')
        shell('run-as', PACKAGE, 'rm', 'files/project')
        fault = False
        shell('wm', 'user-rotation', 'lock', '0')
        wait_for(retry, tap=True, rotation='0')
        wait_for(consent, deny_notifications=True)
        capture('provider-consent')
        print(f'PASS {args.lang}: large-font storage, startup recovery, back, rotation, preview, share, consent')
    finally:
        if fault:
            shell('run-as', PACKAGE, 'rm', '-f', 'files/project')
        shell('wm', 'user-rotation', 'free')
        if original_scale == 'null':
            shell('settings', 'delete', 'system', 'font_scale')
        else:
            shell('settings', 'put', 'system', 'font_scale', original_scale)


if __name__ == '__main__':
    main()
