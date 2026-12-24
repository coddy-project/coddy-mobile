"""Save the verified signing workflow bundle as a Google Play Internal testing draft."""
import hashlib
import http.client
import json
import os
import re
import sys
from pathlib import Path

from play_upload import verify_digest
from release import MOBILE, run, version_code

HOST = 'androidpublisher.googleapis.com'
APP = '/androidpublisher/v3/applications/dev.coddy.mobile'
EDITS = APP + '/edits'
TRACK = 'internal'
COMMIT = ':commit?changesNotSentForReview=true&changesInReviewBehavior=ERROR_IF_IN_REVIEW'


def bundle_details(tag, digest):
    code = version_code(tag)
    if not re.fullmatch('[a-f0-9]{64}', digest):
        raise ValueError('Missing or invalid SHA-256 from the signing job')
    return Path(f'coddy-mobile-android-{tag}.aab'), code


def fetch(tag, digest):
    path, _ = bundle_details(tag, digest)
    run('gh', 'release', 'download', '--repo', MOBILE, '--pattern', path.name, '--', tag)
    verify_digest(path, 'sha256:' + digest)


def request(token, method, path, *, data=None, media=None):
    headers = {'Authorization': f'Bearer {token}', 'Accept': 'application/json'}
    if media is not None:
        body = media
        headers['Content-Type'] = 'application/octet-stream'
    elif data is not None:
        body = json.dumps(data).encode()
        headers['Content-Type'] = 'application/json'
    else:
        body = None
    conn = http.client.HTTPSConnection(HOST, timeout=120 if media is not None else 20)
    try:
        conn.request(method, path, body=body, headers=headers)
        with conn.getresponse() as response:
            if not 200 <= response.status < 300:
                raise ValueError(f'Google Play {method} {path}: HTTP {response.status}')
            raw = response.read()
        if method == 'DELETE' and not raw:
            return {}
        result = json.loads(raw)
        if not isinstance(result, dict):
            raise ValueError('Unexpected Google Play response')
        return result
    finally:
        conn.close()


def objects(response, field):
    values = response.get(field, [])
    if not isinstance(values, list) or not all(isinstance(value, dict) for value in values):
        raise ValueError(f'Unexpected Google Play {field} response')
    return values


def internal_track(api, edit, code):
    available = objects(api('GET', f'{edit}/tracks'), 'tracks')
    candidates = [track for track in available if track.get('track') in {TRACK, 'qa'}]
    if len(candidates) != 1 or candidates[0]['track'] != TRACK:
        raise ValueError('Internal testing track absent or ambiguous (internal/qa)')
    state = candidates[0]
    name = state['track']
    completed, drafts = [], []
    for release in objects(state, 'releases'):
        codes = release.get('versionCodes')
        if not isinstance(codes, list) or not codes or not all(
                isinstance(value, str) and re.fullmatch('[1-9][0-9]{0,9}', value) for value in codes):
            raise ValueError('Unexpected Internal testing release version codes')
        if release.get('status') == 'completed':
            if code <= max(map(int, codes)):
                raise ValueError('Requested version must be newer than completed Internal testing releases')
            completed.append(release)
        elif release.get('status') == 'draft' and codes == [str(code)]:
            drafts.append(release)
        else:
            raise ValueError('Internal testing has an existing draft or staged release; refusing to change it')

    # The Edits resource describes its read results as active releases. Check
    # release lifecycle state as well so pending Console releases block writes.
    summaries = objects(api('GET', f'{APP}/tracks/{name}/releases'), 'releases')
    if len(summaries) >= 20:
        raise ValueError('Internal testing release summary may be truncated')
    summary_drafts = 0
    published_codes = {int(value) for item in completed for value in item['versionCodes']}
    for release in summaries:
        artifacts = objects(release, 'activeArtifacts')
        codes = [item.get('versionCode') for item in artifacts]
        if release.get('track') != name or not codes or not all(type(value) is int for value in codes):
            raise ValueError('Unexpected Internal testing release summary')
        lifecycle = release.get('releaseLifecycleState')
        if lifecycle == 'RELEASE_LIFECYCLE_STATE_PUBLISHED' and set(codes) <= published_codes:
            continue
        if lifecycle == 'RELEASE_LIFECYCLE_STATE_DRAFT' and codes == [code]:
            summary_drafts += 1
        else:
            raise ValueError('Internal testing has a pending or active release not safe to preserve')
    if len(drafts) > 1 or summary_drafts > 1:
        raise ValueError('Internal testing has multiple matching drafts; refusing to change them')
    return name, completed, bool(drafts or summary_drafts)


def deploy(tag, digest, token):
    path, code = bundle_details(tag, digest)
    bundle = path.read_bytes()
    if hashlib.sha256(bundle).hexdigest() != digest:
        raise ValueError('AAB differs from the verified signing job output')
    if not token:
        raise ValueError('Missing Google Play access token')

    def api(method, path, **kwargs):
        return request(token, method, path, **kwargs)

    edit_id = api('POST', EDITS, data={}).get('id')
    if not isinstance(edit_id, str) or not re.fullmatch('[A-Za-z0-9_-]+', edit_id):
        raise ValueError('Invalid Google Play edit ID')
    edit = f'{EDITS}/{edit_id}'
    committing = False
    try:
        name, completed, already_draft = internal_track(api, edit, code)
        track = f'{edit}/tracks/{name}'

        def matches(item):
            return item.get('versionCode') == code and item.get('sha256') == digest

        bundles = objects(api('GET', f'{edit}/bundles'), 'bundles')
        existing = [item for item in bundles if item.get('versionCode') == code]
        if existing and (len(existing) != 1 or not matches(existing[0])):
            raise ValueError('Play already has this version code with a different or unknown SHA-256')
        if already_draft:
            if not existing:
                raise ValueError('Could not confirm the existing draft bundle SHA-256')
            print(f'Internal testing already has the matching draft ({tag}, {code}, {digest})')
            return
        if not existing:
            uploaded = api('POST', f'/upload{edit}/bundles?uploadType=media', media=bundle)
            if not matches(uploaded):
                raise ValueError('Play upload response did not match the signing SHA-256 and version code')

        draft = {'name': tag, 'versionCodes': [str(code)], 'status': 'draft'}
        desired = [*completed, draft]
        updated = api('PUT', track, data={'track': name, 'releases': desired})
        observed = objects(updated, 'releases')
        if (updated.get('track') != name or len(observed) != len(desired)
                or any(observed.count(release) != desired.count(release) for release in desired)):
            raise ValueError('Play did not confirm the draft with completed releases preserved')
        committing = True
        try:
            committed = api('POST', edit + COMMIT)
            if committed.get('id') != edit_id:
                raise ValueError('Unexpected committed edit ID')
        except (ValueError, OSError, http.client.HTTPException) as exc:
            raise ValueError(f'Draft commit not confirmed; inspect Play Console before retrying: {exc}') from exc
        print(f'Saved Internal testing draft ({tag}, {code}, {digest}); no rollout requested')
    finally:
        # Never touch the edit again after a commit attempt: its outcome may be unknown.
        if not committing:
            try:
                api('DELETE', edit)
            except (ValueError, OSError, http.client.HTTPException) as exc:
                print(f'Could not discard uncommitted Play edit: {exc}', file=sys.stderr)


def main():
    tag, digest = os.environ.get('TAG', ''), os.environ.get('AAB_SHA256', '')
    if sys.argv[1:] == ['fetch']:
        fetch(tag, digest)
    elif sys.argv[1:] == ['deploy']:
        deploy(tag, digest, os.environ.get('PLAY_ACCESS_TOKEN', ''))
    else:
        raise ValueError('Expected fetch or deploy')


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, http.client.HTTPException) as exc:
        sys.exit(str(exc))
