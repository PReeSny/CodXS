"""Exercise the release ZIP without touching user PATH, installed commands or profiles."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile


def check(dist, root):
    archive, = dist.glob('codxs-*-windows-amd64.zip')
    pwsh = shutil.which('pwsh')
    local = root/'AppData/Local'
    local.mkdir(parents=True)
    native = root/'codex.exe'
    subprocess.run([shutil.which('go'), 'build', '-o', native,
                    Path(__file__).resolve().parent/'testdata/native.go'], check=True)
    env = {k: os.environ[k] for k in ('SystemRoot', 'WINDIR', 'COMSPEC', 'PATHEXT')}
    env.update(USERPROFILE=str(root), APPDATA=str(root/'Roaming'), LOCALAPPDATA=str(local),
               TEMP=str(root), TMP=str(root), SCOOP=str(root/'scoop'), CODEX_HOME=str(root/'empty'),
               PATH=str(root)+';'+os.environ['SystemRoot']+r'\System32')
    home = root/'.local'
    extracted = root/'offline'
    with zipfile.ZipFile(archive) as z:
        z.extractall(extracted)
    script = extracted/'install.ps1'
    src = script.read_text()
    # Substitute only the user PATH store. Keep the package and admin checks intact.
    script.write_text(src[:src.index('function Get-CodXSUserPath')] + '''
function Get-CodXSUserPath { return $env:Path }
function Set-CodXSUserPath([string]$Value) { $env:Path=$Value }
''' + src[src.index('function Get-CodXSRelease'):])

    def run(*args, error=None):
        executable = Path(args[0]).resolve(strict=True)
        if executable != Path(pwsh).resolve(strict=True):
            assert executable.is_relative_to(root.resolve()) and executable.name == 'codxs.exe'
        assert Path(env['USERPROFILE']) == root and Path(env['LOCALAPPDATA']) == local
        assert Path(env['CODEX_HOME']) == root/'empty'
        proc = subprocess.run(args, env=env, cwd=root, capture_output=True, timeout=60)
        if error:
            assert proc.returncode and error.encode() in proc.stderr, proc.stderr
        elif proc.returncode:
            raise RuntimeError(proc.stderr)
        return proc.stdout

    def setup(*args, **kwargs):
        run(pwsh, '-NoProfile', '-File', script, '-Root', home, '-Native', native, *args, **kwargs)

    def profiles(app, *args):
        return json.loads(run(app, '--json', *args))['data']

    def register(app, data):
        row = profiles(app, 'add', 'fixture')
        profile = Path(row['home'])
        assert data/'profiles' in profile.parents
        for item in ('sentinel','auth.json','config.toml','sessions/session.jsonl','skills/demo/SKILL.md'):
            dest = profile/item
            dest.parent.mkdir(exist_ok=True, parents=True)
            dest.write_bytes(b'{}' if dest.suffix in ('.json','.jsonl') else b'# preserve')
        (data/'catalog').mkdir(exist_ok=True)
        (data/'catalog/sentinel').write_bytes(b'preserve')
        return row['id'], {f: f.read_bytes() for f in data.rglob('*') if f.is_file()
                           and f.name in ('native.txt', 'sentinel', 'config.json', 'auth.json', 'config.toml', 'session.jsonl', 'SKILL.md')}

    def verify(app, state):
        identity, files = state
        assert all(f.read_bytes() == b for f, b in files.items())
        if app:
            assert [p['id'] for p in profiles(app, 'list')['profiles']] == [identity]

    # Use the unmodified package for portable and standalone pin operations.
    portable = root/'ZIP with spaces'
    with zipfile.ZipFile(archive) as z:
        z.extractall(portable)
    direct = portable/'codxs.exe'
    # An inherited registry, catalog or native pin must never override the ZIP.
    env.update(CODXS_HOME=str(root/'trap'), CODXS_CATALOG_HOME=str(root/'trap'),
               CODXS_PROFILES_HOME=str(root/'trap'), CODXS_CODEX_BIN=str(native))
    assert not profiles(direct, 'list')['profiles']
    assert not home.exists()
    portable_data = local/'codxs/Portable'
    row = profiles(direct, 'add', 'portable')
    assert portable_data/'profiles' in Path(row['home']).parents
    assert not (portable_data/'native.txt').exists() and not (root/'trap').exists()
    run(direct, 'open', '--id', row['id'], error='-Portable')
    run(pwsh, '-NoProfile', '-File', portable/'install.ps1', '-Portable', '-Native', native)
    moved = root/'Moved ZIP with spaces'
    portable.rename(moved)
    direct = moved/'codxs.exe'
    assert profiles(direct, 'list')['profiles'][0]['id'] == row['id']
    with direct.open('ab') as f:
        f.write(b'bad')
    run(direct, '--json', 'list', error='Invalid portable package')
    assert not home.exists()
    print('PASS direct portable, isolated data, move, spaces and tampering', flush=True)

    setup()
    app = home/'bin/codxs.exe'
    state = register(app, home/'share/codxs')
    setup('-Update')
    verify(app, state)
    setup('-WinGet', error='Remove the PowerShell')
    assert len(profiles(app, 'list')['profiles']) == 1
    replacement = root/'New CLI path'/'codex.exe'
    replacement.parent.mkdir()
    original = native.read_bytes()
    native.rename(root/'removed.exe')
    pin = home/'share/codxs/native.txt'
    saved = pin.read_bytes()
    def diagnosis(reason):
        p = subprocess.run([app, '--json', 'limits', '--id', state[0]], cwd=root,
                           env=env, capture_output=True, timeout=30)
        obj = json.loads(p.stdout)
        assert p.returncode == 1 and obj['error'] == reason, obj
        if reason == 'codex_missing':
            assert 'login' not in obj['hint'].lower()
    diagnosis('codex_missing')
    replacement.write_bytes(b'not an executable')
    run(pwsh, '-NoProfile', '-File', script, '-Root', home, '-Native', replacement,
        error='Incompatible executable')
    assert pin.read_bytes() == saved
    # A real Windows executable with an unrelated identity must also be rejected.
    shutil.copyfile(Path(os.environ['SystemRoot'])/'System32/where.exe', replacement)
    run(pwsh, '-NoProfile', '-File', script, '-Root', home, '-Native', replacement,
        error='Incompatible executable')
    assert pin.read_bytes() == saved
    replacement.write_bytes(original)
    run(pwsh, '-NoProfile', '-File', script, '-Root', home, '-Native', replacement)
    assert pin.read_text() == str(replacement)
    assert profiles(app, 'list')['profiles'][0]['id'] == state[0]
    diagnosis('authentication_failed')
    native.write_bytes(original)
    run(pwsh, '-NoProfile', '-File', script, '-Root', home, '-Update', '-Native', native)
    verify(app, state)
    print('PASS pin recovery, failed validation, identity and diagnostics', flush=True)
    with app.open('ab') as f:
        f.write(b'fixture')
    setup('-Update')
    assert app.read_bytes() == (extracted/'codxs.exe').read_bytes()
    verify(app, state)
    setup('-Uninstall')
    assert not app.exists()
    verify(None, state)
    setup()
    verify(app, state)
    setup('-Uninstall')
    print('PASS offline ZIP install, replacement, removal, reinstall and data retention', flush=True)

    setup('-WinGet')
    winget_pin = local/'codxs/WinGet/native.txt'
    run(pwsh, '-NoProfile', '-File', script, '-Root', home, '-WinGet', '-Native', replacement)
    assert winget_pin.read_text() == str(replacement)
    setup('-WinGet')
    packages = local/'Microsoft/WinGet/Packages'
    package = packages/'PReeSny.CodXS_WinGet.Source'
    app = package/'codxs.exe'
    for phase in ('install', 'upgrade', 'reinstall'):
        with zipfile.ZipFile(archive) as z:
            z.extractall(package)
        setup('-WinGet')
        if phase == 'install':
            setup(error='managed by WinGet')
            state = register(app, local/'codxs/WinGet')
        verify(app, state)
        package.rename(packages/phase)
        verify(None, state)
    print('PASS simulated WinGet portable layout, replacement, removal, reinstall and data retention')


if __name__ == '__main__':
    subprocess.run(['pwsh', '-NoProfile', '-File', 'scripts/require-windows-x64.ps1'], check=True)
    with tempfile.TemporaryDirectory(prefix='codxs release ') as tmp:
        check(Path(sys.argv[1]).resolve(), Path(tmp))
