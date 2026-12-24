"""Bind a mobile release to an upstream tag and publish one platform at a time."""
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path
from zipfile import ZipFile

AGENT = 'coddy-project/coddy-agent'
MOBILE = 'coddy-project/coddy-mobile'
PACKAGES = {
    'android': ('unsigned.apk', 'unsigned.aab', 'native-debug-symbols.zip'),
    'ios': ('iphoneos-unsigned.zip', 'iphoneos-widget-unsigned.zip', 'iphonesimulator-arm64.zip'),
}


def version_code(tag):
    if not re.fullmatch(r'(?:0|[1-9][0-9]{0,2})\.(?:0|[1-9][0-9]{0,2})\.(?:0|[1-9][0-9]{0,3})', tag):
        raise ValueError('Expected X.Y.Z without prefixes, suffixes or leading zeros')
    major, minor, patch = map(int, tag.split('.'))
    code = major * 10_000_000 + minor * 10_000 + patch
    if not 1 <= code <= 2_100_000_000:
        raise ValueError('Version outside the Android versionCode range')
    return code


def filenames(platform, tag):
    prefix = f'coddy-mobile-{platform}-{tag}'
    names = {f'coddy-{suffix}': f'{prefix}-{suffix}' for suffix in PACKAGES[platform]}
    names['provenance.txt'] = f'{prefix}-provenance.txt'
    names['SHA256SUMS'] = f'{prefix}-SHA256SUMS'
    return names


def pending(tag, uploaded, *, symbols=True, ios=True):
    missing = []
    for platform in PACKAGES:
        if platform == 'ios' and not ios:
            continue
        names = filenames(platform, tag)
        if not symbols:
            names.pop('coddy-native-debug-symbols.zip', None)
        if not set(names.values()) <= uploaded:
            missing.append(platform)
    return missing


def check_binding(message, tag, sha):
    if not re.fullmatch('[a-f0-9]{40}', sha) or message != f'Coddy Agent {tag} {sha}':
        raise ValueError('Mobile tag does not match the upstream release commit')


def run(*args):
    return subprocess.check_output(args, text=True).strip()


def api(path):
    return json.loads(run('gh', 'api', 'repos/' + path))


def sources(tag):
    ref = 'refs/tags/' + tag
    if run('git', 'cat-file', '-t', ref) != 'tag':
        raise ValueError('Expected an annotated mobile tag')
    mobile = run('git', 'rev-parse', '--verify', ref + '^{commit}')
    run('git', 'merge-base', '--is-ancestor', mobile, 'origin/main')
    if os.environ['GITHUB_EVENT_NAME'] == 'push' and mobile != os.environ['GITHUB_SHA']:
        raise ValueError('The mobile tag changed after the push')
    upstream = api(f'{AGENT}/releases/tags/{tag}')
    if upstream['draft'] or upstream['prerelease'] or upstream['tag_name'] != tag:
        raise ValueError('Not a published stable agent release')
    refs = run('git', 'ls-remote', '--exit-code', f'https://github.com/{AGENT}.git', ref, ref + '^{}')
    commits = {name: oid for oid, name in (line.split() for line in refs.splitlines())}
    agent = commits.get(ref + '^{}', commits[ref])
    check_binding(run('git', 'tag', '-l', '--format=%(contents)', tag), tag, agent)
    if api(f'{AGENT}/compare/{agent}...main')['merge_base_commit']['sha'] != agent:
        raise ValueError('Agent release is not on main')
    return mobile, agent


def assets(tag):
    release = api(f'{MOBILE}/releases/tags/{tag}')
    if release['draft'] or release['prerelease']:
        raise ValueError('Refusing to modify a draft or prerelease')
    return {item['name']: item['digest'] for item in release['assets'] if item['state'] == 'uploaded'}


def prepare(tag):
    code = version_code(tag)
    mobile, agent = sources(tag)
    tags = run('gh', 'api', '--paginate', f'repos/{MOBILE}/releases?per_page=100',
               '--jq', '.[].tag_name').splitlines()
    if tag not in tags:
        notes = (f'Built from [Coddy Agent {tag}](https://github.com/{AGENT}/releases/tag/{tag}) '
                 f'(`{agent}`) and Coddy Mobile `{mobile}`.\n\n'
                 'Use the upload-signed Android AAB for Play and the matching native debug '
                 'symbols ZIP for crash reports. Device packages require signing.\n\n'
                 f'[Build status](https://github.com/{MOBILE}/actions/runs/{os.environ["GITHUB_RUN_ID"]})')
        latest = not any(version_code(t) > code for t in tags if re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+', t))
        run('gh', 'release', 'create', tag, '--repo', MOBILE, '--verify-tag', '--title',
            f'Coddy Mobile {tag}', '--notes', notes, f'--latest={str(latest).lower()}')
    # Older tags run their own build and publisher and never produced a symbol archive.
    symbols = bool(run('git', 'ls-tree', '--name-only', mobile, '--', 'android/native-symbols.py'))
    ios = os.environ.get('MOBILE_IOS_ENABLED', '').lower() == 'true'
    platforms = pending(tag, assets(tag).keys(), symbols=symbols, ios=ios)
    with open(os.environ['GITHUB_OUTPUT'], 'a') as out:
        print(f'tag={tag}\ncode={code}\nagent={agent}\nmobile={mobile}', file=out)
        print('platforms=' + json.dumps(platforms), file=out)
    print(tag, mobile, agent, platforms)


def native_files(path):
    with ZipFile(path) as archive:
        result = {}
        for name in archive.namelist():
            if name.endswith(('.so', '.so.dbg')):
                with archive.open(name) as f:
                    result[name] = hashlib.file_digest(f, 'sha256').digest()
        if not result:
            raise ValueError('Missing native files in ' + path.name)
        return result


def check_android_retry(tag, names, existing, src, dest):
    # Container timestamps may differ on a retry. The native payload must not.
    for source, target in names.items():
        if target not in existing or not source.endswith(('.apk', '.aab', '.zip')):
            continue
        with (src / source).open('rb') as f:
            if existing[target] == 'sha256:' + hashlib.file_digest(f, 'sha256').hexdigest():
                continue
        run('gh', 'release', 'download', tag, '--repo', MOBILE, '-p', target, '-D', str(dest))
        if native_files(dest / target) != native_files(src / source):
            raise ValueError('Published Android native files differ: ' + target)


def publish(tag, platform, mobile, agent):
    version_code(tag)
    names = filenames(platform, tag)
    src = Path('artifact')
    if set(p.name for p in src.iterdir()) != names.keys():
        raise ValueError('Unexpected artifact contents')
    provenance = dict(line.split('=', 1) for line in (src / 'provenance.txt').read_text().splitlines() if '=' in line)
    expected = dict(mobile_sha=mobile, agent_sha=agent, platform=platform, release_tag=tag)
    if not expected.items() <= provenance.items():
        raise ValueError('Wrong source revisions or platform')
    dest = Path('publish')
    dest.mkdir(exist_ok=True)
    existing = assets(tag)
    if platform == 'android':
        check_android_retry(tag, names, existing, src, dest)
    checksums = []
    for source, target in names.items():
        if source == 'SHA256SUMS':
            continue
        # A retry may complete a partial upload. Never replace published files,
        # and checksum the bytes on GitHub, not a second build with new timestamps.
        if target in existing:
            digest = existing[target]
        else:
            path = dest / target
            (src / source).rename(path)
            with path.open('rb') as f:
                digest = 'sha256:' + hashlib.file_digest(f, 'sha256').hexdigest()
            run('gh', 'release', 'upload', tag, str(path), '--repo', MOBILE)
        if not digest or not re.fullmatch('sha256:[0-9a-f]{64}', digest):
            raise ValueError('Missing asset digest: ' + target)
        checksums.append(f'{digest[7:]}  {target}\n')
    manifest = dest / names['SHA256SUMS']
    manifest.write_text(''.join(checksums))
    if manifest.name not in existing:
        run('gh', 'release', 'upload', tag, str(manifest), '--repo', MOBILE)
    actual = assets(tag)
    for line in checksums:
        digest, name = line.split()
        if actual[name] != 'sha256:' + digest:
            raise ValueError('Uploaded digest mismatch: ' + name)
    if actual[manifest.name] != 'sha256:' + hashlib.sha256(manifest.read_bytes()).hexdigest():
        raise ValueError('Published manifest does not match assets')


if __name__ == '__main__':
    {'prepare': prepare, 'publish': publish}[sys.argv[1]](*sys.argv[2:])
