# SPDX-License-Identifier: GPL-3.0-or-later
"""Keep the verified 1536 guest, kernel, drivers and helpers except the panel and GPU runtime."""
from pathlib import Path
from zipfile import ZipFile
import sys

root = Path('build/apk')
replace = {'lib/arm64-v8a/'+name: (root/name).read_bytes() for name in
           ['libidroidpanel.so', 'libgpuhost.so', 'libreims_vgpu.so', 'libreims_vgpu_compile.so']}
replace['assets/revision.txt'] = (sys.argv[1]+'\n').encode()
with ZipFile('original.apk') as base, ZipFile(root/'base.apk', 'a') as out:
    assert 'classes.dex' in out.namelist()
    assert replace.keys() <= set(base.namelist())
    for item in base.infolist():
        name = item.filename
        if not name.startswith(('lib/', 'assets/')):
            continue
        data = replace[name] if name in replace else base.read(name)
        item.extra = b''
        out.writestr(item, data)
with ZipFile('original.apk') as base, ZipFile(root/'base.apk') as out:
    assert len(set(out.namelist())) == len(out.namelist())
    for name in base.namelist():
        if name.startswith(('lib/', 'assets/')):
            assert out.read(name) == (replace[name] if name in replace else base.read(name)), name
    assert b'O3_FAST' in replace['lib/arm64-v8a/libgpuhost.so']
    assert b'O3_NO_COLOR_AFBC' in replace['lib/arm64-v8a/libreims_vgpu.so']
    assert b'o3_fast' in out.read('classes.dex')
