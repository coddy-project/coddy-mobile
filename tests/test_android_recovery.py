import re
import shutil
import subprocess
import tempfile
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
ANDROID = ROOT / 'android'
JAVA = ANDROID / 'src/dev/coddy/mobile'


class AndroidRecoveryTest(unittest.TestCase):
    def test_native_copy_is_available_in_both_languages(self):
        expected = {
            'startup_title', 'storage_title', 'storage_message', 'storage_upgrade',
            'session_only', 'save_on_device', 'recovery_retry', 'recovery_details',
            'recovery_storage', 'recovery_core', 'recovery_session', 'recovery_page',
            'recovery_renderer', 'details_title', 'details_message', 'details_share',
            'import_success', 'import_failed', 'import_too_large', 'external_confirm',
            'remote_connect', 'notification_channel', 'notification_working', 'turn_done',
            'turn_error', 'turn_permission', 'turn_question', 'widget_open',
        }
        translations = []
        for directory in ('values', 'values-ru'):
            path = ANDROID / 'res' / directory / 'strings.xml'
            self.assertTrue(path.is_file(), f'missing native strings in {directory}')
            translations.append({item.attrib['name']: item.text for item in ET.parse(path).getroot()})
        self.assertLessEqual(expected, set(translations[0]))
        self.assertEqual(set(translations[0]), set(translations[1]))
        for key in translations[0]:
            self.assertEqual(re.findall(r'%\d+\$[sd]', translations[0][key]),
                             re.findall(r'%\d+\$[sd]', translations[1][key]), key)

    def test_failures_have_native_actions_without_destroying_the_main_view(self):
        main = (JAVA / 'MainActivity.java').read_text()
        self.assertNotIn('Please restart the app.', main)
        self.assertNotIn('container.removeAllViews()', main)
        self.assertIn('onRenderProcessGone', main)
        self.assertIn('onReceivedHttpError', main)
        self.assertIn('moveTaskToBack(true)', main)
        self.assertIn('new ScrollView(this)', main)
        self.assertIn('Intent.createChooser', main)
        self.assertNotIn('e.getMessage()', main)

    def test_page_recovery_cannot_prompt_for_notifications_or_start_a_watch(self):
        main = (JAVA / 'MainActivity.java').read_text()
        self.assertNotIn('android.permission.POST_NOTIFICATIONS', main)
        self.assertNotIn('startForegroundService(', main)

    def test_renderer_loss_never_guesses_a_target_or_replays_a_document(self):
        main = (JAVA / 'MainActivity.java').read_text()
        renderer = main.split('public boolean onRenderProcessGone', 1)[1].split('            }', 1)[0]
        # A failed restore can leave approvedRemote null even with a pending remote receipt.
        self.assertNotIn('approvedRemote', renderer)
        self.assertNotIn('openWebView(', renderer)
        self.assertNotIn('committedPage', renderer)
        self.assertIn('releaseWebView(true)', renderer)
        self.assertIn('recovery_close', renderer)

    def test_archive_requests_end_with_their_webview(self):
        main = (JAVA / 'MainActivity.java').read_text()
        release = main.split('private void releaseWebView(', 1)[1].split('\n    }', 1)[0]
        self.assertIn('completeZipInput(null)', release)
        self.assertIn('cancelArchiveSave()', release)
        self.assertLess(release.index('cancelArchiveSave()'), release.index('view.destroy()'))

    def test_document_provider_cannot_stall_turn_monitoring(self):
        main = (JAVA / 'MainActivity.java').read_text()
        worker = re.search(r'new TurnMonitor\(this, (\w+)\)', main).group(1)
        for method in ('dispatchDroppedZip', 'saveArchiveResult', 'onActivityResult'):
            body = main.split('void ' + method + '(', 1)[1].split('\n    }', 1)[0]
            self.assertNotIn(worker + '.execute(', body)

    def test_archive_cancellation_never_waits_for_document_provider(self):
        main = (JAVA / 'MainActivity.java').read_text()
        cancel = main.split('void cancelArchiveSave(', 1)[1].split('\n    }', 1)[0]
        self.assertNotIn('synchronized (save)', cancel)
        self.assertIn('volatile boolean cancelled', main)

    def test_drop_requires_archive_listener_acknowledgement(self):
        main = (JAVA / 'MainActivity.java').read_text()
        drop = main.split('void dispatchDroppedZip(', 1)[1].split('\n    }', 1)[0]
        self.assertIn('cancelable:true', drop)
        self.assertIn('R.string.import_update', drop)

    def test_touch_import_stays_available_except_during_recovery(self):
        main = (JAVA / 'MainActivity.java').read_text()
        mode = main.split('private void updateInputMode(', 1)[1].split('\n    }', 1)[0]
        self.assertIn('importBar.setVisibility(statusView == null ? View.VISIBLE : View.GONE)', mode)
        self.assertNotIn('setOnLongClickListener', mode)

    def test_non_get_document_failure_has_an_exit_instead_of_resubmitting(self):
        main = (JAVA / 'MainActivity.java').read_text()
        failure = main.split('private void pageFailure(', 1)[1].split('private void showStarting', 1)[0]
        self.assertIn('"GET".equals(request.getMethod())', failure)
        self.assertIn('recovery_close', failure)
        self.assertNotIn('reload()', failure)

    def test_report_contains_only_checked_versions_and_stable_codes(self):
        source = JAVA / 'AndroidRecovery.java'
        self.assertTrue(source.is_file(), 'missing allowlisted native diagnostic report')
        with tempfile.TemporaryDirectory() as output:
            compiler = ['javac'] if shutil.which('javac') else ['java', '-m', 'jdk.compiler/com.sun.tools.javac.Main']
            subprocess.run([*compiler, '-d', output, str(source), str(ROOT / 'tests/AndroidRecoveryTest.java')], check=True)
            subprocess.run(['java', '-cp', output, 'dev.coddy.mobile.AndroidRecoveryTest'], check=True)

    def test_status_read_gate_coalesces_hints_without_losing_wakes(self):
        with tempfile.TemporaryDirectory() as output:
            compiler = ['javac'] if shutil.which('javac') else ['java', '-m', 'jdk.compiler/com.sun.tools.javac.Main']
            subprocess.run([*compiler, '-d', output, str(JAVA / 'StatusReadGate.java'),
                            str(JAVA / 'TurnOwnership.java'),
                            str(ROOT / 'tests/StatusReadGateTest.java')], check=True)
            subprocess.run(['java', '-cp', output, 'dev.coddy.mobile.StatusReadGateTest'], check=True)


if __name__ == '__main__':
    unittest.main()
