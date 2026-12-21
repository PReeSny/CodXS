"""Prepare or recheck a local Windows candidate. Never publish or overwrite a release."""
import argparse
import hashlib
from pathlib import Path
import re
import subprocess
import zipfile
import tempfile
import shutil

PUBLIC = (
    'README.md', 'CHANGELOG.md', 'LICENSE', 'THIRD-PARTY-NOTICES', 'SECURITY.md',
    'CONTRIBUTING.md', 'scripts/install.ps1', 'scripts/codxs-admin.ps1',
    'docs/CLI.md', 'docs/CATALOG-V1.md', 'docs/media/codxs.gif', 'docs/media/accounts.png',
    'docs/media/global-instructions.gif', 'docs/MIGRATION.md',
)


def git(*args):
    return subprocess.check_output(['git', *args])


def manifest(files):
    return ''.join(f'{hashlib.sha256(data).hexdigest()}  {name}\n'
                   for name, data in sorted(files.items())).encode()


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def package_manifests(root, version, archive, digest):
    package = 'PReeSny.CodXS'
    homepage = 'https://github.com/PReeSny/CodXS'
    url = f'{homepage}/releases/download/v{version}/{archive}'
    common = f'PackageIdentifier: {package}\nPackageVersion: {version}\n'
    parts = {
        'version': ('', 'DefaultLocale: en-US\n'),
        'defaultLocale': ('.locale.en-US', f"""PackageLocale: en-US
Publisher: PReeSny
PackageName: CodXS
PackageUrl: {homepage}
License: MIT
LicenseUrl: {homepage}/blob/v{version}/LICENSE
ShortDescription: Independent, open-source multi-account workspace manager for Codex.
InstallationNotes: Open CodXS to detect Codex CLI. Use Settings > Advanced to select a trusted executable.
"""),
        'installer': ('.installer', f"""InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
  - RelativeFilePath: codxs.exe
    PortableCommandAlias: codxs
Commands:
  - codxs
Installers:
  - Architecture: x64
    InstallerUrl: {url}
    InstallerSha256: {digest.upper()}
"""),
    }
    files = {}
    for kind, (suffix, body) in parts.items():
        name = f'winget/{package}{suffix}.yaml'
        schema = 'https://aka.ms/winget-manifest.' + kind + '.1.9.0.schema.json'
        header = f'# yaml-language-server: $schema={schema}\n\n'
        files[name] = (header + common + body + f'ManifestType: {kind}\nManifestVersion: 1.9.0\n').encode()
    with tempfile.TemporaryDirectory() as tmp:
        for item in (archive, 'SHA256SUMS'):
            shutil.copyfile(root/item, Path(tmp)/item)
        subprocess.run(['pwsh', '-NoProfile', '-File', 'scripts/new-scoop-manifest.ps1',
                        '-Dist', tmp, '-Version', version], check=True)
        files['codxs.json'] = (Path(tmp)/'codxs.json').read_bytes()
    return files


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('output', type=Path)
    parser.add_argument('--verify', action='store_true')
    args = parser.parse_args()
    root = args.output
    rev = git('rev-parse', 'HEAD').decode().strip()
    require(not git('status', '--porcelain'), 'A clean checkout is required.')
    version = re.search(rb'var version = "([0-9A-Za-z.-]+)"', git('show', rev+':cmd/codxs/main.go'))[1].decode()
    info = subprocess.check_output(['go', 'version', '-m', args.binary]).decode()
    for key in ('vcs.revision='+rev, 'vcs.modified=false', 'GOOS=windows', 'GOARCH=amd64',
                '-trimpath=true', 'github.com/PReeSny/codxs/cmd/codxs'):
        require(key in info, 'Invalid build metadata for '+key)
    files = {name.removeprefix('scripts/'): git('show', rev+':'+name) for name in PUBLIC}
    for path, data in files.items():
        if path.endswith('.md'):
            doc = data.decode('utf-8')
            require(not any(bad in doc for bad in ('\ufffd', '\xc3\xa7', '\xc3\xa3', '\xc3\xaa', '\xc2\xb7', '\xe2\u20ac', '\xe2\u2020', '\xe2\x86')),
                    'Check document encoding: '+path)
    files['codxs.portable'] = b'codxs-portable-v1\n'
    files['codxs.exe'] = args.binary.read_bytes()
    files['SHA256SUMS'] = manifest(files)
    name = 'codxs-'+version+'-windows-amd64'
    folder = root/name
    archive = root/(name+'.zip')
    if not args.verify:
        root.mkdir(parents=True, exist_ok=True)
        require(not any(root.iterdir()), 'Choose an empty output directory.')
        folder.mkdir()
        with zipfile.ZipFile(archive, 'x', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
            for path, data in sorted(files.items()):
                (folder/path).parent.mkdir(parents=True, exist_ok=True)
                (folder/path).write_bytes(data)
                z.writestr(path, data)
        (root/'install.ps1').write_bytes(files['install.ps1'])
    external = manifest({archive.name: archive.read_bytes(), 'install.ps1': files['install.ps1'],
                         name+'/codxs.exe': files['codxs.exe'], name+'/SHA256SUMS': files['SHA256SUMS']})
    if not args.verify:
        (root/'SHA256SUMS').write_bytes(external)
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    generated = package_manifests(root, version, archive.name, digest)
    external += manifest(generated)
    if not args.verify:
        (root/'winget').mkdir()
        for path, data in generated.items():
            (root/path).write_bytes(data)
        (root/'SHA256SUMS').write_bytes(external)
    for path, data in generated.items():
        require((root/path).read_bytes() == data, 'Incorrect manifest '+path)
    require(set((root/'winget').iterdir()) == {root/k for k in generated if k.startswith('winget/')},
            'Unexpected WinGet manifest')
    require((root/'SHA256SUMS').read_bytes() == external, 'Incorrect outer manifest')
    require((root/'install.ps1').read_bytes() == files['install.ps1'], 'Incorrect bootstrap')
    require(set(files) == {x.relative_to(folder).as_posix() for x in folder.rglob('*') if x.is_file()},
            'Unexpected package files')
    with zipfile.ZipFile(archive) as z:
        require(sorted(files) == sorted(z.namelist()) and z.testzip() is None, 'Invalid ZIP')
        for path, data in files.items():
            require(z.read(path) == (folder/path).read_bytes() == data, 'Invalid payload '+path)
    print('Verified', rev, archive, len(files), 'entries')


if __name__ == '__main__':
    main()
