#requires -Version 7.2
[CmdletBinding()]
param(
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$')][string]$Repository='PReeSny/CodXS',
    [Parameter(Mandatory)][ValidatePattern('^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9a-zA-Z][0-9a-zA-Z.-]*)?$')][string]$Version,
    [string]$Dist=(Join-Path $PSScriptRoot '../dist')
)
$ErrorActionPreference='Stop'
$archive="codxs-$Version-windows-amd64.zip"
$hash=(Get-FileHash -LiteralPath (Join-Path $Dist $archive) -Algorithm SHA256).Hash.ToLowerInvariant()
$manifest=Get-Content -LiteralPath (Join-Path $Dist 'SHA256SUMS')
if(@($manifest | Where-Object { $_ -ceq "$hash  $archive" }).Count -ne 1){throw 'Release ZIP differs from SHA256SUMS'}
$homepage="https://github.com/$Repository"
$doc=Get-Content -LiteralPath "$PSScriptRoot/scoop/codxs.json" -Raw | ConvertFrom-Json
$doc.version=$Version
$doc.homepage=$homepage
$doc.architecture.'64bit'.url="$homepage/releases/download/v$Version/$archive"
$doc.architecture.'64bit'.hash=$hash
$doc | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath (Join-Path $Dist 'codxs.json') -Encoding utf8NoBOM
