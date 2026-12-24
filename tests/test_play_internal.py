import hashlib
import sys
import unittest
from pathlib import Path
from unittest.mock import call, patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'scripts'))
import play_internal as play


class PlayInternalTest(unittest.TestCase):
    tag = '1.5.38'
    code = 10050038
    aab = b'verified signing-job AAB'
    digest = hashlib.sha256(aab).hexdigest()
    app = '/androidpublisher/v3/applications/dev.coddy.mobile'
    root = app + '/edits'
    edit = root + '/edit1'
    track = edit + '/tracks/internal'
    upload = '/upload' + edit + '/bundles?uploadType=media'
    commit = edit + ':commit?changesNotSentForReview=true&changesInReviewBehavior=ERROR_IF_IN_REVIEW'
    draft = {'name': tag, 'versionCodes': [str(code)], 'status': 'draft'}
    completed = {'name': '1.5.37', 'versionCodes': ['10050037'], 'status': 'completed',
                 'releaseNotes': [{'language': 'en-US', 'text': 'Existing notes'}], 'inAppUpdatePriority': 2}
    published = {'track': 'internal', 'releaseLifecycleState': 'RELEASE_LIFECYCLE_STATE_PUBLISHED',
                 'activeArtifacts': [{'versionCode': 10050037}]}
    bundle = {'versionCode': code, 'sha256': digest}
    start = call('token', 'POST', root, data={})
    get_tracks = call('token', 'GET', edit + '/tracks')
    get_summaries = call('token', 'GET', app + '/tracks/internal/releases')
    get_bundles = call('token', 'GET', edit + '/bundles')
    send_bundle = call('token', 'POST', upload, media=aab)
    finish = call('token', 'POST', commit)
    discard = call('token', 'DELETE', edit)

    def setUp(self):
        self.api = self.enterContext(patch.object(play, 'request'))
        self.enterContext(patch.object(Path, 'read_bytes', return_value=self.aab))
        self.enterContext(patch('builtins.print'))

    def tracks(self, *releases):
        return {'tracks': [self.state(*releases), {'track': 'production'}]}

    def state(self, *releases):
        return {'track': 'internal', 'releases': list(releases)}

    def update(self, *releases):
        return call('token', 'PUT', self.track, data=self.state(*releases))

    def deploy(self, *responses):
        self.api.side_effect = [{'id': 'edit1'}, *responses]
        play.deploy(self.tag, self.digest, 'token')

    def assert_calls(self, *expected):
        self.assertEqual(self.api.call_args_list, [self.start, self.get_tracks, *expected])

    def test_completed_release_kept_verbatim_when_new_draft_is_saved(self):
        self.deploy(self.tracks(self.completed), {'releases': [self.published]}, {}, self.bundle,
                    self.state(self.draft, self.completed), {'id': 'edit1'})
        self.assert_calls(self.get_summaries, self.get_bundles, self.send_bundle,
                          self.update(self.completed, self.draft), self.finish)

    def test_active_rollout_or_other_draft_is_never_updated(self):
        for release in ({**self.draft, 'status': 'halted'}, {**self.draft, 'status': 'inProgress'},
                        {**self.draft, 'versionCodes': ['10050036']}):
            with self.subTest(release=release), self.assertRaisesRegex(ValueError, 'existing draft or staged'):
                self.api.reset_mock()
                self.deploy(self.tracks(self.completed, release), {})
            self.assert_calls(self.discard)

    def test_older_version_cannot_replace_completed_release(self):
        with self.assertRaisesRegex(ValueError, 'must be newer'):
            self.deploy(self.tracks({**self.completed, 'versionCodes': ['10050039']}), {})
        self.assert_calls(self.discard)

    def test_missing_or_ambiguous_internal_track_is_not_updated(self):
        for tracks in ([], [{'track': 'qa'}], [{'track': 'internal'}, {'track': 'qa'}]):
            with self.subTest(tracks=tracks), self.assertRaisesRegex(ValueError, 'absent or ambiguous'):
                self.api.reset_mock()
                self.deploy({'tracks': tracks}, {})
            self.assert_calls(self.discard)

    def test_console_draft_absent_from_edit_snapshot_still_blocks_upload(self):
        for suffix in ('DRAFT', 'NOT_SENT_FOR_REVIEW', 'IN_REVIEW'):
            summary = {**self.published, 'releaseLifecycleState': 'RELEASE_LIFECYCLE_STATE_' + suffix}
            with self.subTest(suffix=suffix), self.assertRaisesRegex(ValueError, 'pending or active'):
                self.api.reset_mock()
                self.deploy(self.tracks(self.completed), {'releases': [summary]}, {})
            self.assert_calls(self.get_summaries, self.discard)

    def test_matching_draft_plus_completed_is_a_no_op_on_retry(self):
        summary = {**self.published, 'releaseLifecycleState': 'RELEASE_LIFECYCLE_STATE_DRAFT',
                   'activeArtifacts': [{'versionCode': self.code}]}
        self.deploy(self.tracks(self.completed), {'releases': [self.published, summary]},
                    {'bundles': [self.bundle]}, {})
        self.assert_calls(self.get_summaries, self.get_bundles, self.discard)

    def test_matching_bundle_can_be_reused_if_no_draft_exists(self):
        self.deploy(self.tracks(), {}, {'bundles': [self.bundle]}, self.state(self.draft), {'id': 'edit1'})
        self.assert_calls(self.get_summaries, self.get_bundles, self.update(self.draft), self.finish)

    def test_mismatched_existing_bundle_prevents_any_change(self):
        with self.assertRaisesRegex(ValueError, 'different or unknown SHA-256'):
            self.deploy(self.tracks(self.draft), {}, {'bundles': [{**self.bundle, 'sha256': 'wrong'}]}, {})
        self.assert_calls(self.get_summaries, self.get_bundles, self.discard)

    def test_unverified_draft_cannot_be_treated_as_a_success(self):
        with self.assertRaisesRegex(ValueError, 'Could not confirm'):
            self.deploy(self.tracks(self.draft), {}, {}, {})
        self.assert_calls(self.get_summaries, self.get_bundles, self.discard)

    def test_play_must_confirm_both_digest_and_version(self):
        for field, wrong in [('sha256', 'wrong'), ('versionCode', self.code + 1)]:
            with self.subTest(field=field), self.assertRaisesRegex(ValueError, 'upload response did not match'):
                self.api.reset_mock()
                self.deploy(self.tracks(), {}, {}, {**self.bundle, field: wrong}, {})
            self.assert_calls(self.get_summaries, self.get_bundles, self.send_bundle, self.discard)

    def test_non_draft_or_loss_of_completed_release_is_not_committed(self):
        for releases in ([self.completed, {**self.draft, 'status': 'completed'}], [self.draft]):
            with self.subTest(releases=releases), self.assertRaisesRegex(ValueError, 'did not confirm'):
                self.api.reset_mock()
                self.deploy(self.tracks(self.completed), {}, {}, self.bundle, self.state(*releases), {})
            self.assert_calls(self.get_summaries, self.get_bundles, self.send_bundle,
                              self.update(self.completed, self.draft), self.discard)

    def test_uncertain_or_rejected_commit_is_not_replayed_or_deleted(self):
        for error in (TimeoutError('Lost response'), ValueError('HTTP 400')):
            with self.subTest(error=error), self.assertRaisesRegex(ValueError, 'inspect Play Console before retrying'):
                self.api.reset_mock()
                self.deploy(self.tracks(), {}, {}, self.bundle, self.state(self.draft), error)
            self.assert_calls(self.get_summaries, self.get_bundles, self.send_bundle, self.update(self.draft), self.finish)

    def test_invalid_input_never_reaches_github_or_play(self):
        for tag in ('$(id)', '--help', '1.5.*'):
            with self.subTest(tag=tag), patch.object(play, 'run') as run:
                with self.assertRaises(ValueError):
                    play.fetch(tag, self.digest)
                run.assert_not_called()
        for digest in ('not-a-sha', '0' * 64):
            with self.assertRaises(ValueError):
                play.deploy(self.tag, digest, 'token')
        self.api.assert_not_called()

    def test_fetch_checks_exact_release_filename_and_signing_job_sha(self):
        path = Path('coddy-mobile-android-1.5.38.aab')
        with patch.object(play, 'run') as run, patch.object(play, 'verify_digest') as verify:
            play.fetch(self.tag, self.digest)
        run.assert_called_once_with('gh', 'release', 'download', '--repo', 'coddy-project/coddy-mobile',
                                    '--pattern', path.name, '--', self.tag)
        verify.assert_called_once_with(path, 'sha256:' + self.digest)


if __name__ == '__main__':
    unittest.main()
