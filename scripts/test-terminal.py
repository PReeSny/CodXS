"""Windows only. Loopback releases, fake user PATH and isolated command discovery."""
import hashlib
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import threading
import zipfile
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

Path = pathlib.Path
scripts = Path(__file__).resolve().parent
admin = (scripts / 'codxs-admin.ps1').read_bytes()
setup = (scripts / 'install.ps1').read_text(encoding='utf8')
version = '0.8.0-rc.4'
stable = '0.7.0'


def sha(b):
    return hashlib.sha256(b).hexdigest()


def make_zip(v):
    stage = b'Set-CodXSFile $Source $exe $Expected'
    script = admin
    if v == '0.6.0':
        assert stage in admin
        script = admin.replace(stage, stage+b"; throw 'interrupted'")
    files = {'codxs.exe': v.encode(), 'codxs-admin.ps1': script, 'install.ps1': setup.encode()}
    files['SHA256SUMS'] = ''.join(f'{sha(b)}  {n}\n' for n, b in files.items()).encode()
    z = io.BytesIO()
    with zipfile.ZipFile(z, 'w') as archive:
        for n, b in files.items():
            archive.writestr(n, b)
    return z.getvalue()


assets = {}
releases = []
for i, v in enumerate(['0.6.0', stable, version, '0.9.0', '1.0.0']):
    file = f'codxs-{v}-windows-amd64.zip'
    content = make_zip(v)
    release = dict(tag_name='v'+v, published_at=f'2026-01-0{i+1}T00:00:00Z',
                   prerelease=v == version, draft=v == '1.0.0',
                   assets=[dict(name=file, digest='sha256:'+sha(content)), dict(name='SHA256SUMS')])
    if v == '0.9.0':
        release['assets'].pop(0)
    releases.insert(0, release)
    assets[f'/releases/download/v{v}/{file}'] = content
    assets[f'/releases/download/v{v}/SHA256SUMS'] = f'{sha(content)}  {file}\n'.encode()
    assets[f'/releases/tags/v{v}'] = json.dumps(release).encode()
assets['/releases'] = json.dumps(releases).encode()


class Local(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        _, mode, path = self.path.partition('/test/')
        mode, _, path = path.partition('/')
        data = assets.get('/'+path.split('?')[0])
        if not data:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header('Content-Type', 'application/json' if data[:1] in (b'[', b'{') else 'application/octet-stream')
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        if path.endswith('.zip'):
            if mode == 'broken':
                data = data[:10]
                self.close_connection = True
            if mode == 'corrupt':
                data = b'X'+data[1:]
        self.wfile.write(data)


def run(host, root, origin):
    print('Testing', host, flush=True)
    root.mkdir()
    home = root / 'home with spaces'
    temp = root / 'temp'
    temp.mkdir()
    native = root / 'codex.exe'
    path = root / 'user-path'
    path.write_text('%USERPROFILE%\\tools')
    env = {k: os.environ[k] for k in ('SystemRoot', 'WINDIR', 'COMSPEC', 'PATHEXT', 'LOCALAPPDATA')}
    env.update(APPDATA=str(root/'roaming'), CODEX_HOME=str(root/'empty'), LOCALAPPDATA=str(root/'local-data'), PATH=str(root)+';'+os.environ['SystemRoot']+r'\System32', TEMP=str(temp), TMP=str(temp),
               SCOOP=str(root/'scoop'), MOCK_USER_PATH=str(path), USERPROFILE=str(root))
    source = setup[:setup.index('function Get-CodXSUserPath')] + r'''
function Get-CodXSUserPath { [IO.File]::ReadAllText($env:MOCK_USER_PATH) }
function Set-CodXSUserPath([string]$Value) { [IO.File]::WriteAllText($env:MOCK_USER_PATH,$Value) }
''' + setup[setup.index('function Get-CodXSRelease'):]
    source = source.replace('https://api.github.com/repos', origin).replace('https://github.com', origin)
    assert 'Registry]' not in source and 'https://' not in source and 'SetEnvironmentVariable' not in source
    entry = root / 'install.ps1'
    entry.write_text(source)
    target = home / 'bin/codxs.exe'
    data = home / 'share/codxs'
    runner = data / 'native.txt'

    def execute(*args, fail=False):
        p = subprocess.run([host, '-NoProfile', '-NonInteractive', '-File', *args],
                           cwd=root, env=env, capture_output=True, timeout=60)
        if (p.returncode != 0) != bool(fail) or (fail and fail.encode() not in p.stderr+p.stdout):
            raise AssertionError((args, p.returncode, p.stdout, p.stderr))
        assert not list(temp.glob('codxs-setup-*'))
        return p.stdout

    def invoke(*args, mode='good', fail=False):
        remote = [] if mode is None else ['-Repository', 'test/'+mode]
        return execute(entry, '-Root', home, *remote, *args, fail=fail)

    invoke(fail='Codex CLI not found')
    subprocess.run([shutil.which('go'), 'build', '-o', native,
                    Path(__file__).resolve().parent/'testdata/native.go'], check=True)
    # Approve only this synthetic binary in the private installer copy.
    source = source.replace("$known=''", "$known='"+sha(native.read_bytes())+"'")
    entry.write_text(source.replace('[Runtime.InteropServices.RuntimeInformation]::OSArchitecture', "'Arm64'"))
    invoke(fail='Windows x64')
    entry.write_text(source)
    invoke(mode='corrupt', fail='SHA-256')
    invoke(mode='broken', fail='download')
    assert not target.exists() and path.read_text() == '%USERPROFILE%\\tools'
    # Force a failure after the binary has been placed. No PATH or files may leak.
    invoke('-Version', '0.6.0', fail='install failed')
    assert not target.exists() and not runner.exists() and path.read_text() == '%USERPROFILE%\\tools'
    invoke()
    assert target.read_text() == stable and runner.read_text() == str(native)
    assert path.read_text() == '%USERPROFILE%\\tools;'+str(target.parent)
    marker = data / 'registry/sentinel'
    marker.parent.mkdir()
    marker.write_bytes(b'local')
    invoke()
    assert not (data/'previous-codxs.exe').exists()
    (root/'codxs.exe').write_bytes(b'foreign')
    invoke(fail='Another codxs')
    (root/'codxs.exe').unlink()
    invoke('-Update', '-Prerelease')
    assert target.read_text() == version
    invoke('-Update', '-Version', version, mode='corrupt', fail='SHA-256')
    invoke('-Update', '-Version', version, mode='broken', fail='download')
    assert target.read_text() == version and (data/'previous-codxs.exe').read_text() == stable
    invoke('-Rollback', mode=None)
    assert target.read_text() == stable
    invoke('-Version', 'v'+version)
    assert target.read_text() == version
    assert path.read_text().count(str(target.parent)) == 1
    invoke('-Version', '0.9.0', fail='compatible')
    assert marker.read_bytes() == b'local'

    # Use a private copy of the real Scoop hook with the synthetic PowerShell root.
    dist = root/'dist'
    dist.mkdir()
    archive = dist/f'codxs-{version}-windows-amd64.zip'
    archive.write_bytes(make_zip(version))
    (dist/'SHA256SUMS').write_text(f'{sha(archive.read_bytes())}  {archive.name}\n')
    subprocess.run([shutil.which('pwsh'), '-NoProfile', '-File', scripts/'new-scoop-manifest.ps1',
                    '-Repository', 'test/good', '-Version', version, '-Dist', dist], check=True)
    manifest = json.loads((dist/'codxs.json').read_text())
    item = manifest['architecture']['64bit']
    assert item['hash'] == sha(archive.read_bytes()) and item['url'].endswith('/'+archive.name)
    persist = root/'persist'
    hook = root/'hook.ps1'
    code = '\n'.join(manifest['pre_install']).replace('-ScoopPersist', '-Root $localRoot -ScoopPersist')
    hook.write_text("param($dir,$persist_dir,$localRoot,[switch]$global)\n$ErrorActionPreference='Stop'\n"+code)
    first = root/'first'
    with zipfile.ZipFile(archive) as z:
        z.extractall(first)
    env['CODXS_SCOOP_NATIVE'] = str(native)
    execute(hook, first, persist, home, fail='PowerShell copy')
    invoke('-Uninstall', mode=None)
    assert not target.exists() and marker.read_bytes() == b'local'
    execute(hook, first, persist, home, '-global', fail='per user')
    execute(hook, first, persist, home)
    assert all((first/item).exists() for item in manifest['bin']) and (first/'share/codxs/native.txt').read_text() == str(native)
    first.joinpath('share/codxs/data').write_text('keep')
    persist.mkdir()
    (first/manifest['persist']).rename(persist/'share')
    second = root/'second'
    with zipfile.ZipFile(archive) as z:
        z.extractall(second)
    execute(hook, second, persist, home)
    assert not (second/'share').exists() and (persist/'share/codxs/data').read_text() == 'keep'
    (root/'scoop/apps/codxs/current').mkdir(parents=True)
    invoke(fail='managed by Scoop')
    print('PASS', host, flush=True)


if __name__ == '__main__':
    with ThreadingHTTPServer(('127.0.0.1', 0), Local) as server, tempfile.TemporaryDirectory() as workspace:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        try:
            for shell in sys.argv[1:] or ['powershell', 'pwsh']:
                run(shutil.which(shell), Path(workspace)/shell, f'http://127.0.0.1:{server.server_port}')
        finally:
            server.shutdown()
