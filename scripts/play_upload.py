"""Check the unsigned release against its CI artifact and attach a Play upload bundle."""
import hashlib
import os
import re
import subprocess
import sys
import xml.etree.ElementTree as ET
from pathlib import Path
from zipfile import ZipFile

from release import MOBILE, api, assets, run, sources, version_code

UNSIGNED = Path('unsigned.aab')
SIGNED = Path('signed.aab')


def digest(path):
    with path.open('rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()


def verify_digest(path, expected):
    if 'sha256:' + digest(path) != expected:
        raise ValueError(f'Unexpected SHA-256 for {path.name}')


def check_run(info, tag, mobile):
    tagged = info['event'] == 'push' and info['head_sha'] == mobile and info['head_branch'] == tag
    retry = info['event'] == 'workflow_dispatch' and info['head_branch'] == 'main'
    if info['path'] != '.github/workflows/release.yaml' or not (tagged or retry):
        raise ValueError('Not the tagged mobile release build')


def check_manifest(xml, tag):
    root = ET.fromstring(xml)
    android = '{http://schemas.android.com/apk/res/android}'
    app = root.find('application')
    if (root.get('package') != 'dev.coddy.mobile' or app is None
            or app.get(android + 'debuggable', 'false') != 'false'
            or root.get(android + 'versionName') != tag
            or root.get(android + 'versionCode') != str(version_code(tag))):
        raise ValueError('Unexpected Android package, version or debug flag')


def payload(path):
    result = {}
    with ZipFile(path) as z:
        for item in z.infolist():
            name = item.filename
            if item.is_dir() or re.fullmatch(r'META-INF/(MANIFEST\.MF|[^/]+\.(SF|RSA))', name, re.I):
                continue
            if name in result:
                raise ValueError('Duplicate bundle entry')
            with z.open(item) as f:
                result[name] = hashlib.file_digest(f, 'sha256').digest()
    return result


def check_payload(src, signed):
    if payload(src) != payload(signed):
        raise ValueError('Signing changed the bundle payload')


def download(tag, name):
    run('gh', 'release', 'download', tag, '--repo', MOBILE, '-p', name)
    return Path(name)


def prepare(tag):
    code = version_code(tag)
    mobile, agent = sources(tag)
    prefix = f'coddy-mobile-android-{tag}'
    available = assets(tag)
    proof = download(tag, prefix + '-provenance.txt')
    verify_digest(proof, available[proof.name])
    fields = dict(line.split('=', 1) for line in proof.read_text().splitlines() if '=' in line)
    expected = dict(mobile_sha=mobile, agent_sha=agent, release_tag=tag, version_code=str(code),
                    platform='android')
    if not expected.items() <= fields.items():
        raise ValueError('Unexpected release provenance')
    match = re.fullmatch(rf'https://github.com/{MOBILE}/actions/runs/([0-9]+)', fields['run'])
    if not match:
        raise ValueError('Invalid build URL')
    route = f"{MOBILE}/actions/runs/{match[1]}"
    info = api(route)
    check_run(info, tag, mobile)
    if fields['event'] != info['event']:
        raise ValueError('Unexpected workflow trigger')
    # The release is mutable. Only sign bytes from the original build artifact.
    name = f"coddy-mobile-android-{agent}-attempt-{fields['run_attempt']}"
    [artifact] = [a for a in api(route + '/artifacts')['artifacts'] if a['name'] == name and not a['expired']]
    archive = Path('android.zip')
    with archive.open('xb') as f:
        subprocess.run(['gh', 'api', f"repos/{MOBILE}/actions/artifacts/{artifact['id']}/zip"],
                       stdout=f, check=True)
    verify_digest(archive, artifact['digest'])
    with ZipFile(archive) as z:
        if z.read('provenance.txt') != proof.read_bytes():
            raise ValueError('Build provenance does not match the release')
        UNSIGNED.write_bytes(z.read('coddy-unsigned.aab'))
    verify_digest(UNSIGNED, available[prefix + '-unsigned.aab'])
    jar = os.environ['BUNDLETOOL_JAR']
    verify_digest(Path(jar), 'sha256:378b5434cd1378bef6b2bc527b8c7f0ff2584b273830335bce54d6d0813c8584')
    check_manifest(run('java', '-jar', jar, 'dump', 'manifest', '--bundle=unsigned.aab'), tag)
    if prefix + '.aab' in available:
        existing = download(tag, prefix + '.aab')
        verify_digest(existing, available[existing.name])
        existing.rename(SIGNED)
        check_payload(UNSIGNED, SIGNED)


def publish(tag):
    version_code(tag)
    check_payload(UNSIGNED, SIGNED)
    available = assets(tag)
    path = Path(f'coddy-mobile-android-{tag}.aab')
    verify_digest(UNSIGNED, available[path.stem + '-unsigned.aab'])
    SIGNED.rename(path)
    checksum = Path(path.name + '.sha256')
    checksum.write_text(f'{digest(path)}  {path.name}\n')
    for file in (path, checksum):
        if file.name not in available:
            run('gh', 'release', 'upload', tag, str(file), '--repo', MOBILE)
        verify_digest(file, assets(tag)[file.name])
        print(file.name, digest(file))


if __name__ == '__main__':
    {'prepare': prepare, 'publish': publish}[sys.argv[1]](sys.argv[2])
