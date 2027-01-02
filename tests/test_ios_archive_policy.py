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

    def test_external_zip_copy_does_not_share_the_status_queue(self):
        self.assertIn('private let archiveQueue = DispatchQueue(label: "coddy.archive")', HOST)
        staging = section('private func stageOpenArchive(', 'func webView(_ view: WKWebView, runJavaScriptTextInput')
        self.assertIn('archiveQueue.async', staging)
        self.assertNotIn('queue.async', staging)
        self.assertLess(staging.index('archiveQueue.async'), staging.index('startAccessingSecurityScopedResource()'))

    def test_javascript_alerts_complete_and_only_trusted_main_frame_is_presented(self):
        handler = section('runJavaScriptAlertPanelWithMessage message: String,',
                          'private func archiveDispatchFailed(')
        self.assertEqual(handler.count('completionHandler()'), 1)
        self.assertLess(handler.index('completionHandler()'), handler.index('guard '))
        guard = ('guard view === webView, frame.isMainFrame, isAllowed(frame.request.url), '
                 'isAllowed(view.url) else { return }')
        self.assertIn(guard, handler)
        self.assertLess(handler.index(guard), handler.index('archiveAlert(message, message)'))

    def test_pending_open_waits_for_trusted_page(self):
        dispatch = section('private var canDispatchArchive:', 'func showImportPicker()')
        self.assertIn('ready && archivePageReady && webView != nil && isAllowed(webView.url)', dispatch)
        opening = section('func openImport(', 'private func stageOpenArchive(')
        self.assertIn('guard canDispatchArchive else { pendingImport = url; return }', opening)
        finished = section('didFinish navigation:', 'private func smokeStep()')
        self.assertIn('archivePageReady = isAllowed(webView.url)', finished)
        self.assertLess(finished.index('if archivePageReady {'), finished.index('pendingImport = nil'))
        self.assertLess(finished.index('pendingImport = nil'), finished.index('openImport(url)'))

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
