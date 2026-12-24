#!/usr/bin/env python3
"""Validate an unsigned AAB with a disposable signing key and universal APK."""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile
import xml.etree.ElementTree as ET


def run(*args, env=None):
    result = subprocess.run(args, text=True, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, env=env)
    if result.returncode:
        raise RuntimeError(f'{args[0]} failed: {result.stdout}')
    return result.stdout


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('bundle', type=Path)
    parser.add_argument('--symbols', type=Path)
    parser.add_argument('--bundletool', type=Path, required=True)
    parser.add_argument('--build-tools', type=Path, required=True)
    parser.add_argument('--version-code', required=True)
    parser.add_argument('--version-name', required=True)
    args = parser.parse_args()
    bundle = str(args.bundle.resolve())
    java_tmp = ('-Djava.io.tmpdir=' + os.environ['TMPDIR'],) if os.environ.get('TMPDIR') else ()
    bt = ('java', *java_tmp, '-jar', str(args.bundletool.resolve()))
    run(*bt, 'validate', '--bundle=' + bundle)
    xml = run(*bt, 'dump', 'manifest', '--bundle=' + bundle)
    root = ET.fromstring(xml)
    ns = '{http://schemas.android.com/apk/res/android}'
    assert root.attrib[ns + 'versionCode'] == args.version_code
    assert root.attrib[ns + 'versionName'] == args.version_name
    app = root.find('application')
    assert app is not None and app.get(ns + 'debuggable', 'false') == 'false'
    assert app.get(ns + 'extractNativeLibs') == 'false'
    config = run(*bt, 'dump', 'config', '--bundle=' + bundle)
    assert 'PAGE_ALIGNMENT_16K' in config
    with zipfile.ZipFile(bundle) as archive:
        names = set(archive.namelist())
        expected = {f'base/lib/{abi}/{name}' for abi in ('arm64-v8a', 'x86_64')
                    for name in ('libcoddy.so', 'libcoddy_jni.so')}
        assert {n for n in names if n.startswith('base/lib/') and n.endswith('.so')} == expected
        if args.symbols:
            prefix = 'BUNDLE-METADATA/com.android.tools.build.debugsymbols/'
            symbols = {name.removeprefix('base/lib/') for name in expected}
            assert {n for n in names if n.startswith(prefix)} == {prefix + n + '.dbg' for n in symbols}
            with zipfile.ZipFile(args.symbols) as debug:
                assert sorted(debug.namelist()) == sorted(symbols)
                for name in symbols:
                    assert debug.read(name) == archive.read(prefix + name + '.dbg')
        assert not any(n.upper().startswith('META-INF/') and n.upper().endswith(('.RSA', '.DSA', '.EC')) for n in names)
    with tempfile.TemporaryDirectory(prefix='aab-test-') as tmp:
        tmp = Path(tmp)
        key = str(tmp / 'disposable.p12')
        signed = str(tmp / 'signed.aab')
        apks = str(tmp / 'test.apks')
        env = dict(os.environ, TEST_ONLY_PASSWORD='temporary-test-password')
        password_file = tmp / 'test-password'
        password_file.write_text(env['TEST_ONLY_PASSWORD'] + '\n')
        password_file.chmod(0o600)
        run('keytool', '-genkeypair', '-keystore', key, '-storetype', 'PKCS12',
            '-alias', 'test', '-storepass:env', 'TEST_ONLY_PASSWORD',
            '-keypass:env', 'TEST_ONLY_PASSWORD', '-keyalg', 'RSA', '-keysize', '2048',
            '-validity', '1', '-dname', 'CN=Disposable AAB Test', env=env)
        signer = ('java', '-m', 'jdk.jartool/sun.security.tools.jarsigner.Main')
        run(*signer, '-keystore', key, '-storepass:env', 'TEST_ONLY_PASSWORD',
            '-signedjar', signed, bundle, 'test', env=env)
        run(*signer, '-verify', signed)
        run(*bt, 'validate', '--bundle=' + signed)
        run(*bt, 'build-apks', '--bundle=' + signed, '--output=' + apks,
            '--mode=universal', '--ks=' + key, '--ks-key-alias=test',
            '--ks-pass=file:' + str(password_file), '--key-pass=file:' + str(password_file), env=env)
        with zipfile.ZipFile(apks) as archive:
            archive.extract('universal.apk', tmp)
        apk = str(tmp / 'universal.apk')
        run(str(args.build_tools / 'zipalign'), '-c', '-P', '16', '4', apk)
        run(str(args.build_tools / 'apksigner'), 'verify', '--verbose', apk)
        with zipfile.ZipFile(apk) as archive:
            assert not any(n.endswith('.dbg') or n.startswith('BUNDLE-METADATA/') for n in archive.namelist())
            libs = [i for i in archive.infolist() if i.filename.startswith('lib/') and i.filename.endswith('.so')]
            assert {i.filename for i in libs} == {n.removeprefix('base/') for n in expected}
            assert all(i.compress_type == zipfile.ZIP_STORED for i in libs)
    print('AAB packaging, disposable signature, universal APK and 16 KiB ZIP alignment: OK')


if __name__ == '__main__':
    main()
