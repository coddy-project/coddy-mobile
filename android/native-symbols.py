"""Split Android ELF debug data before packaging and verify the GNU build IDs."""
import re
import subprocess
import sys
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo


def inspect(readelf, path):
    info = subprocess.check_output([readelf, '-SW', '-n', path], env={'LC_ALL': 'C'})
    ids = re.findall(rb'Build ID: ([0-9a-f]+)', info)
    if len(ids) != 1:
        raise ValueError(f'Expected one GNU build ID in {path}')
    sections = set(re.findall(rb'\]\s+(\.\w+)\s+', info))
    return ids[0], sections & {b'.debug_info', b'.debug_line', b'.symtab'}


def split(ndk, work, output):
    readelf = ndk / 'llvm-readelf'
    with ZipFile(output, 'w') as archive:
        for lib in sorted((work / 'native').glob('*/*.so')):
            name = lib.relative_to(work / 'native').as_posix()
            debug = work / 'symbols' / (name + '.dbg')
            debug.parent.mkdir(parents=True, exist_ok=True)
            before, sections = inspect(readelf, lib)
            if len(sections) != 3:
                raise ValueError(f'Missing debug data in {name}. Run ./build-core.sh android first.')
            subprocess.run([ndk / 'llvm-objcopy', '--only-keep-debug', lib, debug], check=True)
            subprocess.run([ndk / 'llvm-strip', '--strip-unneeded', lib], check=True)
            if inspect(readelf, debug) != (before, sections) or inspect(readelf, lib) != (before, set()):
                raise ValueError(f'Bad symbol or runtime ELF for {name}')
            print(f'{name} build ID: {before.decode()}')
            archive.writestr(ZipInfo(name), debug.read_bytes(), compress_type=ZIP_DEFLATED)


if __name__ == '__main__':
    split(*map(Path, sys.argv[1:]))
