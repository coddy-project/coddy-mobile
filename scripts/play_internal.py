"""Roll out the verified signing workflow bundle to Google Play Internal testing."""
import hashlib
import http.client
import json
import os
import re
import sys
import time
from pathlib import Path

from play_upload import verify_digest
from release import MOBILE, run, version_code

HOST = 'androidpublisher.googleapis.com'
APP = '/androidpublisher/v3/applications/dev.coddy.mobile'
EDITS = APP + '/edits'
TRACK = 'internal'
PUBLISHED = 'RELEASE_LIFECYCLE_STATE_PUBLISHED'
COMMIT = ':commit?changesInReviewBehavior=ERROR_IF_IN_REVIEW'


def bundle_details(tag, digest):
    code = version_code(tag)
    if not re.fullmatch('[a-f0-9]{64}', digest):
        raise ValueError('Missing or invalid SHA-256 from the signing job')
    return Path(f'coddy-mobile-android-{tag}.aab'), code


def fetch(tag, digest):
    path, _ = bundle_details(tag, digest)
    run('gh', 'release', 'download', '--repo', MOBILE, '--pattern', path.name, '--', tag)
    verify_digest(path, 'sha256:' + digest)


def error_detail(raw, token):
    # Only include Play's diagnostic fields, never headers, metadata or a raw body.
    try:
        body = json.loads(raw)
    except (ValueError, UnicodeError):
        return ''
    error = body.get('error') if isinstance(body, dict) else None
    if not isinstance(error, dict):
        return ''
    parts = [error.get('status')]
    for key in ('details', 'errors'):
        items = error.get(key)
        if isinstance(items, list):
            parts.extend(item.get('reason') for item in items if isinstance(item, dict))
    parts.append(error.get('message'))
    text = ' '.join(part for part in parts if isinstance(part, str)).replace(token, '[redacted]')
    text = re.sub(r'(?i)bearer\s+\S+|https?://\S+|[\w.+-]+@[\w.-]+', '[redacted]', text)
    return ' '.join(text.split())[:500]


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
                detail = error_detail(response.read(16384), token)
                raise ValueError(f'Google Play {method} {path}: HTTP {response.status} {detail}'.rstrip())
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


def release_states(api):
    summaries = objects(api('GET', f'{APP}/tracks/{TRACK}/releases'), 'releases')
    if len(summaries) >= 20:
        raise ValueError('Internal testing release summary may be truncated')
    states = {}
    for release in summaries:
        codes = [item.get('versionCode') for item in objects(release, 'activeArtifacts')]
        state = release.get('releaseLifecycleState')
        if release.get('track') != TRACK or not codes or not isinstance(state, str):
            raise ValueError('Unexpected Internal testing release summary')
        for value in codes:
            if type(value) is not int or value <= 0 or value in states:
                raise ValueError('Unexpected Internal testing artifact')
            states[value] = state
    return states


def internal_track(api, edit, code):
    available = objects(api('GET', f'{edit}/tracks'), 'tracks')
    candidates = [track for track in available if track.get('track') in {TRACK, 'qa'}]
    if len(candidates) != 1 or candidates[0]['track'] != TRACK:
        raise ValueError('Internal testing track absent or ambiguous (internal/qa)')
    active = set()
    for release in objects(candidates[0], 'releases'):
        if release.get('status') != 'completed':
            raise ValueError('Internal testing has an existing draft or staged release; refusing to change it')
        codes = release.get('versionCodes')
        if not isinstance(codes, list) or not codes or not all(
                isinstance(value, str) and re.fullmatch('[1-9][0-9]{0,9}', value) for value in codes):
            raise ValueError('Unexpected Internal testing release version codes')
        active.update(map(int, codes))
    if active and code < max(active):
        raise ValueError('Requested version must be newer than completed Internal testing releases')
    # The edit snapshot may omit a pending release created in Play Console.
    states = release_states(api)
    if states != {value: PUBLISHED for value in active}:
        raise ValueError('Internal testing has a pending or active release inconsistent with the edit')
    print(f'Internal testing before rollout: published version codes {sorted(active)}')
    return code in active


def confirm_publication(api, code):
    for attempt in range(13):
        if attempt:
            time.sleep(10)
        state = release_states(api).get(code)
        if state == PUBLISHED:
            return
        if state:
            break
    raise ValueError(f'Play accepted the edit but publication of {code} is not confirmed '
                     f'({state or "not listed"}); inspect Play Console before retrying')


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
        already_published = internal_track(api, edit, code)
        track = f'{edit}/tracks/{TRACK}'

        def matches(item):
            return item.get('versionCode') == code and item.get('sha256') == digest

        bundles = objects(api('GET', f'{edit}/bundles'), 'bundles')
        existing = [item for item in bundles if item.get('versionCode') == code]
        if existing and (len(existing) != 1 or not matches(existing[0])):
            raise ValueError('Play already has this version code with a different or unknown SHA-256')
        if already_published:
            if not existing:
                raise ValueError('Could not confirm the published bundle SHA-256')
            print(f'Internal testing already PUBLISHED ({tag}, {code}, {digest})')
            return
        if not existing:
            uploaded = api('POST', f'/upload{edit}/bundles?uploadType=media', media=bundle)
            if not matches(uploaded):
                raise ValueError('Play upload response did not match the signing SHA-256 and version code')

        release = {'name': tag, 'versionCodes': [str(code)], 'status': 'completed'}
        updated = api('PUT', track, data={'track': TRACK, 'releases': [release]})
        observed = objects(updated, 'releases')
        if (updated.get('track') != TRACK or len(observed) != 1
                or any(observed[0].get(key) != value for key, value in release.items())):
            raise ValueError('Play did not confirm the requested Internal testing rollout')
        committing = True
        try:
            committed = api('POST', edit + COMMIT)
            if committed.get('id') != edit_id:
                raise ValueError('Unexpected committed edit ID')
        except (ValueError, OSError, http.client.HTTPException) as exc:
            raise ValueError(f'Rollout commit not confirmed; inspect Play Console before retrying: {exc}') from exc
        confirm_publication(api, code)
        print(f'Internal testing PUBLISHED ({tag}, {code}, {digest})')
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
