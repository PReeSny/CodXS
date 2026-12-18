#requires -Version 7.2
param([Parameter(Mandatory)][string]$Dist,[Parameter(Mandatory)][string]$Version,[string]$SchemaFile)
$ErrorActionPreference='Stop'
& "$PSScriptRoot/require-windows-x64.ps1"
$root=Join-Path ([IO.Path]::GetTempPath()) ('codxs scoop '+[guid]::NewGuid())
$persist_dir="$root/persist/codxs"
$null=[IO.Directory]::CreateDirectory($persist_dir)
$archive="codxs-$Version-windows-amd64.zip"
Copy-Item -LiteralPath "$Dist/$archive","$Dist/SHA256SUMS" -Destination $root
$json=Get-Content "$Dist/codxs.json" -Raw
if($SchemaFile -and !($json | Test-Json -SchemaFile $SchemaFile)){throw 'manifest schema'}
$manifest=$json | ConvertFrom-Json
if($manifest.architecture.'64bit'.hash -ne (Get-FileHash "$root/$archive").Hash){throw 'manifest hash'}
$global=$false
$env:LOCALAPPDATA="$root/local-data"
$localRoot="$root/user/.local"
$native="$root/codex.exe"
go build -o $native "$PSScriptRoot/testdata/native.go"
if($LASTEXITCODE){throw "native fixture"}
$scriptText=($manifest.pre_install -join [Environment]::NewLine).Replace('-ScoopPersist','-Root $localRoot -ScoopPersist')
$hook=[scriptblock]::Create($scriptText)
$env:CODEX_HOME="$root/empty"
foreach($v in 'first','second','reinstall'){
    $dir="$root/apps/codxs/$v"
    [IO.Compression.ZipFile]::ExtractToDirectory("$root/$archive",$dir)
    if($v -eq 'second'){
        $next=[IO.Path]::GetFullPath("$root/new cli/codex.exe")
        $null=[IO.Directory]::CreateDirectory((Split-Path $next))
        [IO.File]::Move($native,$next)
        $native=$next
    }
    $env:CODXS_SCOOP_NATIVE=$native
    & $hook
    if($v -ne 'first' -and [IO.File]::ReadAllText("$persist_dir/share/codxs/native.txt") -ne $native){throw 'Scoop native recovery'}
    $share=Join-Path $dir $manifest.persist
    if([IO.Directory]::Exists($share)){[IO.Directory]::Move($share,"$persist_dir/share")}
    $null=New-Item -ItemType Junction -Path $share -Target "$persist_dir/share"
    $app=Join-Path $dir $manifest.bin[0]
    if($manifest.bin.Count -ne 1){throw 'unexpected Scoop alias'}
    if($v -eq 'first'){
        $profile=(& $app --json add sample | ConvertFrom-Json).data
        if(!$profile.id -or !$profile.home.StartsWith([IO.Path]::GetFullPath($persist_dir))){throw 'versioned profile path'}
    } elseif($v -eq 'second'){
        # Retire only the synthetic version. Never follow or delete the junction.
        $first=[IO.Path]::GetFullPath("$root/apps/codxs/first")
        if((Resolve-Path -LiteralPath $first).Path -ne $first -or (Get-Item -LiteralPath $first).LinkType){throw 'unexpected fixture path'}
        Rename-Item -LiteralPath $first -NewName retired
    }
    $rows=(& $app --json list | ConvertFrom-Json).data.profiles
    if($LASTEXITCODE -or $rows.Count -ne 1 -or $rows[0].id -ne $profile.id){throw 'persistence'}
    if($v -eq 'second'){
        if((Get-Item -LiteralPath $dir).LinkType -or (Resolve-Path $dir).Path -ne [IO.Path]::GetFullPath("$root/apps/codxs/second")){throw 'unexpected version'}
        Rename-Item -LiteralPath $dir -NewName removed
        if(!(Test-Path -LiteralPath $profile.home)){throw 'lost profile'}
    }
}
'PASS local Scoop hooks, two versions, persistent share junction and reinstall after retirement'
