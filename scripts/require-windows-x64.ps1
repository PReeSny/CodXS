$ErrorActionPreference = 'Stop'
if (-not $IsWindows -or [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') {
    throw 'CodXS requires native Windows x64 and PowerShell 7.'
}
$target = go env GOHOSTOS GOHOSTARCH GOOS GOARCH
if ($LASTEXITCODE -ne 0 -or ($target -join '/') -ne 'windows/amd64/windows/amd64') {
    throw 'CodXS requires Windows amd64 for both Go host and target.'
}
