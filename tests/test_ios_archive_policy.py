"""Source-policy checks for the iOS host (no Apple SDK required)."""
import unittest
from pathlib import Path

HOST = (Path(__file__).resolve().parents[1] / 'ios/main.swift').read_text()


def section(start, end):
    return HOST.split(start, 1)[1].split(end, 1)[0]


class IOSArchivePolicyTest(unittest.TestCase):
    def test_only_active_export_picker_callbacks_are_processed(self):
        callbacks = section('func documentPicker(', 'private var archiveDirectory')
        self.assertNotIn('openImport(', callbacks)
        self.assertEqual(callbacks.count('guard controller === exportPicker'), 2)

    def test_export_cleanup_waits_for_dismissal_and_checks_id(self):
        cancellation = section('if prompt == "coddy:archive-cancel"', 'guard prompt == "coddy:archive-save"')
        self.assertIn('defaultText == id', cancellation)
        finish = section('private func finishExport(', 'private func alert(')
        self.assertIn('dismiss(animated: true, completion: complete)', finish)
        self.assertLess(finish.index('self.exportID == id'), finish.index('removeItem'))

    def test_one_pending_open_and_one_dispatch_in_flight(self):
        self.assertIn('private var pendingImport: URL?', HOST)
        opening = section('func openImport(', 'private func stageOpenArchive(')
        self.assertIn('pendingImport == nil', opening)
        self.assertIn('!archiveOpenInFlight', opening)
        self.assertIn('Another ZIP is already being opened.', opening)

    def test_dispatch_is_cancelable_and_reports_failure(self):
        picker = section('func showImportPicker()', 'func documentPicker(')
        self.assertIn('cancelable:true', picker)
        self.assertIn('value as? Bool', picker)
        self.assertIn('ZIP import is unavailable in this Coddy build.', picker)
        staging = section('private func stageOpenArchive(', 'func webView(_ view: WKWebView, runJavaScriptTextInput')
        self.assertIn('cancelable:true', staging)
        self.assertIn('value as? Bool', staging)
        self.assertIn('error == nil', staging)
        self.assertIn('removeItem(at: destination)', staging)


if __name__ == '__main__':
    unittest.main()
