& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    $version = '0.8.0-rc.3'
    $file = "codxs-$version-windows-amd64.zip"
    $url = "https://github.com/PReeSny/CodXS/releases/download/v$version/$file"

    $archiveHash = '3d94b815743cc7a7216b4f12a0c5e3775c71df9da8d467c87aab4330b7005ff1'
    $installerHash = '20de46db63b81ec36d0ebfa328ac180faf544f5d7891660cb97c0c9c0f971a2c'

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
