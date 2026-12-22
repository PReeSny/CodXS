& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    $version = '0.8.0-rc.4'
    $file = "codxs-$version-windows-amd64.zip"
    $url = "https://github.com/PReeSny/CodXS/releases/download/v$version/$file"

    $archiveHash = '3cb9f09459b6c83ac4536eb1c253e7f1de61287858d7823175a21a411297cd8f'
    $installerHash = '31096884eeb12a9de34ef13593be1e96e74d0fdf1895587f58e9d07cefb1e912'

    if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT -or
        [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') {
        throw 'CodXS requires Windows x64.'
    }

    $temp = Join-Path ([IO.Path]::GetTempPath()) (
        'codxs-' + [guid]::NewGuid().ToString('N')
    )

    $protocol = [Net.ServicePointManager]::SecurityProtocol
    $created = $false

    try {
        if ($PSVersionTable.PSVersion.Major -eq 5) {
            [Net.ServicePointManager]::SecurityProtocol =
                $protocol -bor [Net.SecurityProtocolType]::Tls12
        }

        $null = New-Item -ItemType Directory -Path $temp
        $created = $true

        $archive = Join-Path $temp $file
        $package = Join-Path $temp 'package'

        Write-Host "Downloading CodXS $version..."

        Invoke-WebRequest -Uri $url -OutFile $archive `
            -UseBasicParsing -TimeoutSec 180

        Write-Host 'Verifying package...'

        if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $archiveHash) {
            throw 'Package integrity check failed.'
        }

        Expand-Archive -LiteralPath $archive -DestinationPath $package

        foreach ($name in 'install.ps1', 'codxs.exe', 'codxs-admin.ps1', 'SHA256SUMS') {
            if (!(Test-Path -LiteralPath (Join-Path $package $name) -PathType Leaf)) {
                throw "Missing package file: $name"
            }
        }

        $installer = Join-Path $package 'install.ps1'

        if ((Get-FileHash -LiteralPath $installer -Algorithm SHA256).Hash -ne $installerHash) {
            throw 'Installer integrity check failed.'
        }

        Write-Host 'Installing CodXS...'

        & $installer

        if (!$?) {
            throw 'CodXS installation failed.'
        }
    }
    finally {
        if ($PSVersionTable.PSVersion.Major -eq 5) {
            [Net.ServicePointManager]::SecurityProtocol = $protocol
        }

        if ($created -and (Test-Path -LiteralPath $temp)) {
            Remove-Item -LiteralPath $temp -Recurse -Force `
                -ErrorAction SilentlyContinue
        }
    }
}
