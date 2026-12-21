#requires -Version 5.1
[CmdletBinding(DefaultParameterSetName='Install')]
param(
    [Parameter(ParameterSetName='Install')][string]$Repository,
    [Parameter(ParameterSetName='Install')][string]$Version,
    [Parameter(ParameterSetName='Install')][switch]$Prerelease,
    [Parameter(ParameterSetName='Install')][switch]$Update,
    [Parameter(ParameterSetName='Portable',Mandatory)][switch]$Portable,
    [Parameter(ParameterSetName='WinGet',Mandatory)][switch]$WinGet,
    [Parameter(ParameterSetName='Rollback',Mandatory)][switch]$Rollback,
    [Parameter(ParameterSetName='Uninstall',Mandatory)][switch]$Uninstall,
    [Parameter(ParameterSetName='Scoop',Mandatory)][string]$ScoopPersist,
    [string]$Native,
    [string]$Root=(Join-Path $HOME '.local')
)
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
if([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT -or
   [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64'){
    throw 'CodXS requires Windows x64.'
}
$Root=[IO.Path]::GetFullPath($Root)
$bin=Join-Path $Root 'bin'
$exe=Join-Path $bin 'codxs.exe'
$admin=Join-Path $bin 'codxs-admin.ps1'
$data=Join-Path $Root 'share/codxs'
$runner=Join-Path $data 'native.txt'

# BEGIN NATIVE RESOLVER
# Also embedded in the Windows launcher. Never execute a PATH shim or npm script.
function Get-CodXSCandidates {
    $dirs=@($env:PATH -split ';' | ForEach-Object {$_.Trim().Trim('"')} | Where-Object {$_ -match '^[a-z]:[\\/]'})
    foreach($dir in $dirs){"$dir\codex.exe"}
    foreach($dir in $dirs + @("$env:APPDATA\npm")){
        $module="$dir\node_modules\@openai\codex"
        foreach($prefix in "$module\node_modules\@openai\codex-win32-x64",$module,"$dir\node_modules\@openai\codex-win32-x64"){
            foreach($leaf in 'bin','codex'){
                "$prefix\vendor\x86_64-pc-windows-msvc\$leaf\codex.exe"
            }
        }
    }
    foreach($base in "$env:LOCALAPPDATA\Microsoft\WinGet","$env:ProgramFiles\WinGet"){
        "$base\Links\codex.exe"
        foreach($pkg in Get-ChildItem -LiteralPath "$base\Packages" -Directory -Filter 'OpenAI.Codex_*' -ErrorAction SilentlyContinue){
            "$($pkg.FullName)\codex.exe"
            "$($pkg.FullName)\bin\codex.exe"
        }
    }
}

function Find-CodXSNative([string]$Path,[string]$Pin){
    if($Path){return Test-CodXSNative $Path '' $true}
    $known=''
    if([IO.File]::Exists("$Pin.sha256")){$known=[IO.File]::ReadAllText("$Pin.sha256").Trim()}
    $saved=''
    if([IO.File]::Exists($Pin)){$saved=[IO.File]::ReadAllText($Pin).Trim()}
    if($saved){
        try {return Test-CodXSNative $saved $known $false} catch {}
    }
    $seen=@{}
    foreach($candidate in Get-CodXSCandidates){
        if(!$candidate -or $candidate -eq $saved -or $seen[$candidate] -or ![IO.File]::Exists($candidate)){continue}
        $seen[$candidate]=$true
        try {return Test-CodXSNative $candidate $known $false} catch {continue}
    }
    throw 'Codex CLI not found or publisher unverified. Select a trusted codex.exe with -Native.'
}

function Test-CodXSNative([string]$Path,[string]$Known,[bool]$Manual){
    if($Path -notmatch '^[a-zA-Z]:[\\/]' -or [IO.Path]::GetFileName($Path) -ne 'codex.exe'){
        throw 'Invalid Codex CLI path. Use -Native with the full local path to codex.exe.'
    }
    if(![IO.File]::Exists($Path)){throw 'Codex CLI missing. Install it separately or supply its new path with -Native.'}
    if(!('CodXSPath' -as [type])){
        Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;
public static class CodXSPath {
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode)]
    public static extern uint GetFinalPathNameByHandle(Microsoft.Win32.SafeHandles.SafeFileHandle h, System.Text.StringBuilder b, uint length, uint flags);
}
"@
    }
    $stream=[IO.File]::Open([IO.Path]::GetFullPath($Path),'Open','Read','Read')
    try {
    $buf=[Text.StringBuilder]::new(32768)
    $n=[CodXSPath]::GetFinalPathNameByHandle($stream.SafeFileHandle,$buf,32768,0)
    if(!$n -or $n -ge 32768 -or $buf.ToString() -notmatch '^\\\\\?\\[a-z]:\\'){throw 'Invalid Codex CLI path.'}
    $resolved=$buf.ToString().Substring(4)
    if([IO.Path]::GetFileName($resolved) -ne 'codex.exe' -or [IO.DriveInfo]::new($resolved.Substring(0,3)).DriveType -eq 'Network'){throw 'Invalid Codex CLI path.'}
    $file=Get-Item -LiteralPath $resolved
    if($file.Attributes -band [IO.FileAttributes]::ReparsePoint){throw 'Invalid Codex CLI path.'}
    $hash=(Get-FileHash -InputStream $stream -Algorithm SHA256).Hash
    if(!$Manual -and $Known -ne $hash){
        $sig=Microsoft.PowerShell.Security\Get-AuthenticodeSignature -LiteralPath $resolved
        if($sig.Status -ne 'Valid' -or $sig.SignerCertificate.GetNameInfo('SimpleName',$false) -notmatch '^OpenAI(,? (LLC|Inc\.?|L\.L\.C\.|OpCo,? LLC))?$'){
            throw 'Unverified publisher'
        }
    }
    $reader=[IO.BinaryReader]::new([IO.File]::OpenRead($file.FullName))
    try {
        if($reader.ReadUInt16() -ne 0x5a4d){throw 'format'}
        $reader.BaseStream.Position=60
        $reader.BaseStream.Position=$reader.ReadUInt32()
        if($reader.ReadUInt32() -ne 0x4550 -or $reader.ReadUInt16() -ne 0x8664){throw 'machine'}
        $reader.BaseStream.Position+=16
        $flags=$reader.ReadUInt16()
        if(($flags -band 0x2002) -ne 2 -or $reader.ReadUInt16() -ne 0x20b){throw 'format'}
    } catch {throw 'Incompatible executable. Select the native Windows amd64 Codex CLI.'}
    finally {$reader.Dispose()}
    # Run only a version probe, with no inherited account settings or credentials.
    $probe=[Diagnostics.Process]::new()
    $tmp=Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
    $null=[IO.Directory]::CreateDirectory($tmp)
    try {
        $info=$probe.StartInfo
        $info.FileName=$file.FullName
        $info.Arguments='--version'
        $info.WorkingDirectory=$tmp
        $info.UseShellExecute=$false
        $info.CreateNoWindow=$true
        $info.RedirectStandardOutput=$true
        $info.RedirectStandardError=$true
        $info.EnvironmentVariables.Clear()
        $info.EnvironmentVariables['SystemRoot']=$env:SystemRoot
        $info.EnvironmentVariables['PATH']="$env:SystemRoot\System32"
        foreach($key in 'USERPROFILE','LOCALAPPDATA','APPDATA','TEMP','TMP','HOME','CODEX_HOME'){$info.EnvironmentVariables[$key]=$tmp}
        $null=$probe.Start()
        $out=$probe.StandardOutput.ReadToEndAsync()
        $err=$probe.StandardError.ReadToEndAsync()
        if(!$probe.WaitForExit(8000)){$probe.Kill();throw 'timeout'}
        if($probe.ExitCode -or !$out.Wait(1000) -or $out.Result.Trim() -cnotmatch '^codex-cli [0-9]+\.[0-9]+\.[0-9]+[-+.\w]*$'){throw 'identity'}
    } catch {throw 'Incompatible executable. Expected codex-cli --version from a trusted Windows amd64 codex.exe.'}
    finally {
        $probe.Dispose()
        try {[IO.Directory]::Delete($tmp,$false)} catch [IO.IOException] {}
    }
    if((Get-FileHash -LiteralPath $resolved).Hash -ne $hash){throw 'Codex CLI changed during verification.'}
    $script:VerifiedDigest=$hash
    return $resolved
    } finally {$stream.Dispose()}
}

function Save-CodXSPin([string]$Pin,[string]$Value){
    $dir=[IO.Path]::GetDirectoryName($Pin)
    $null=[IO.Directory]::CreateDirectory($dir)
    $stage=Join-Path $dir ([guid]::NewGuid().ToString()+'.tmp')
    try {
        [IO.File]::WriteAllText($stage,$Value)
        if([IO.File]::Exists($Pin)){
            if([IO.File]::ReadAllText($Pin).Trim() -eq $Value){return}
            [IO.File]::Replace($stage,$Pin,"$stage.old")
            try {[IO.File]::Delete("$stage.old")} catch [IO.IOException] {Write-Warning "Previous path retained at $stage.old"}
        }else{[IO.File]::Move($stage,$Pin)}
    } finally {[IO.File]::Delete($stage)}
}

function Set-CodXSNative([string]$Pin,[string]$Value){
    Save-CodXSPin $Pin $Value
    Save-CodXSPin "$Pin.sha256" $script:VerifiedDigest
}
# END NATIVE RESOLVER

function Repair-CodXSNative {
    $guard=[IO.File]::Open("$data/.admin.lock",'OpenOrCreate','ReadWrite','None')
    try {
        if([IO.Directory]::Exists("$data/.admin-pending") -or ![IO.File]::Exists($exe)){throw 'Installation changed. Retry recovery.'}
        Set-CodXSNative $runner $Native
    } finally {$guard.Dispose()}
    Write-Host 'Codex CLI path verified.'
}

function Test-CodXSPath([string]$Value) {
    foreach($part in ($Value -split ';')){
        $item=[Environment]::ExpandEnvironmentVariables($part.Trim().Trim('"')).Replace('/','\').TrimEnd('\')
        if($item -eq $bin){return $true}
    }
    return $false
}

function Get-CodXSUserPath {
    $key=[Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
    if(!$key){return ''}
    try {return [string]$key.GetValue('Path','',[Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)}
    finally {$key.Dispose()}
}
function Set-CodXSUserPath([string]$Value) {
    # Preserve unexpanded references such as %USERPROFILE% in REG_EXPAND_SZ.
    $key=[Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
    try {
        if(!$Value){$key.DeleteValue('Path',$false)}
        else {
            $kind=if($key.GetValueNames() -contains 'Path'){$key.GetValueKind('Path')}else{[Microsoft.Win32.RegistryValueKind]::ExpandString}
            $key.SetValue('Path',$Value,$kind)
        }
    } finally {$key.Dispose()}
}

function Get-CodXSRelease {
    if($Repository -notmatch '^[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$'){
        throw 'Use -Repository OWNER/REPO for the trusted CodXS repository.'
    }
    $tagPattern='^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9a-zA-Z][0-9a-zA-Z.-]*)?$'
    $api="https://api.github.com/repos/$Repository/releases"
    if($Version){
        $tag='v'+($Version -creplace '^v','')
        if($tag -cnotmatch $tagPattern){throw 'Invalid version. Use a version such as 0.8.0-rc.4.'}
    }
    $best=$null
    $page=1
    do {
        $uri=if($Version){"$api/tags/$tag"}else{"$api"+'?per_page=100&page='+$page}
        try {$items=Invoke-RestMethod -UseBasicParsing -Uri $uri -TimeoutSec 30 -UserAgent 'CodXS-Setup'}
        catch {throw 'Cannot read GitHub Releases. Check the repository, version, network and API rate limit.'}
        foreach($release in $items){
            $id=$release.tag_name
            if($release.draft -or $id -cnotmatch $tagPattern){continue}
            if($Version){if($id -cne $tag){continue}}
            elseif(!$Prerelease -and ($release.prerelease -or $id.Contains('-'))){continue}
            $file="codxs-$($id.Substring(1))-windows-amd64.zip"
            $assets=@($release.assets | Where-Object {$_.name -ceq $file})
            $sums=@($release.assets | Where-Object {$_.name -ceq 'SHA256SUMS'})
            if($assets.Count -ne 1 -or $sums.Count -ne 1){continue}
            $published=[DateTimeOffset]$release.published_at
            if(!$best -or $published -gt $best.Time){
                $best=@{Time=$published;Tag=$id;File=$file;Digest=$assets[0].digest}
            }
        }
        $page++
    } while(!$Version -and @($items).Count -eq 100)
    if(!$best){throw 'No compatible Windows x64 release. Check -Version or explicitly allow -Prerelease.'}
    return $best
}

function Get-CodXSChecksum([string]$Folder,[string]$Name) {
    $pattern='^([0-9a-fA-F]{64})  '+[regex]::Escape($Name)+'$'
    $rows=@(Get-Content -LiteralPath "$Folder/SHA256SUMS" | Where-Object {$_ -cmatch $pattern})
    if($rows.Count -ne 1){throw "Missing or duplicate SHA-256 for $Name."}
    return $rows[0].Substring(0,64)
}

function Save-CodXSRelease([string]$Folder) {
    $release=Get-CodXSRelease
    Write-Host "Downloading CodXS $($release.Tag) for Windows x64..."
    $base="https://github.com/$Repository/releases/download/$($release.Tag)"
    $file=$release.File
    $archive="$Folder/$file"
    try {
        foreach($asset in 'SHA256SUMS',$file){
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile "$Folder/$asset" -TimeoutSec 180 -UserAgent 'CodXS-Setup'
        }
    } catch {throw 'Release download failed. Check the connection and retry.'}
    $hash=Get-CodXSChecksum $Folder $file
    if(($release.Digest -and $release.Digest -ne "sha256:$hash") -or (Get-FileHash -LiteralPath $archive).Hash -ne $hash){
        throw 'Release download SHA-256 mismatch. Installation stopped.'
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip=[IO.Compression.ZipFile]::OpenRead($archive)
    try {
        $payload=Join-Path $Folder 'payload'
        $null=[IO.Directory]::CreateDirectory($payload)
        foreach($name in 'codxs.exe','codxs-admin.ps1','SHA256SUMS'){
            $entries=@($zip.Entries|Where-Object {$_.FullName -ceq $name})
            if($entries.Count -ne 1){throw "Invalid release entry for $name."}
            [IO.Compression.ZipFileExtensions]::ExtractToFile($entries[0],"$payload/$name")
        }
        return $payload
    } finally {$zip.Dispose()}
}

function Invoke-CodXSAdmin([string]$Script,[string]$Action,[string]$Binary,[string]$Hash) {
    $verified=@{}
    if($Action -in 'install','update'){$verified.NativeDigest=$script:VerifiedDigest}
    $response=& $Script $Action -Root $Root -Binary $Binary -Sha256 $Hash -Native $Native @verified | ConvertFrom-Json
    if($LASTEXITCODE -or !$response.ok -or $response.version -ne 1){
        switch($response.error){
            'no_previous_binary' {throw 'No previous CodXS version is available.'}
            'hash_mismatch' {throw 'The binary does not match its SHA-256.'}
            'not_installed' {throw 'No PowerShell installation found.'}
            default {throw "CodXS $Action failed ($($response.error)). Close CodXS and retry with the verified package."}
        }
    }
}

# WinGet owns the portable files. Only the separate native CLI pin belongs here.
$wingetHome=Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet'
$scoopHome=if($env:SCOOP){$env:SCOOP}else{Join-Path $HOME 'scoop'}
if($Portable){
    $pin=Join-Path $env:LOCALAPPDATA 'codxs\Portable\native.txt'
    Set-CodXSNative $pin (Find-CodXSNative $Native $pin)
    Write-Host 'Portable Codex CLI path verified. Run .\codxs.exe from the extracted ZIP.'
    return
}
if($WinGet){
    if([IO.File]::Exists($exe) -or [IO.File]::Exists($admin) -or (Test-Path -LiteralPath "$scoopHome/apps/codxs/current")){
        throw 'Remove the PowerShell or Scoop installation before using WinGet.'
    }
    foreach($command in Get-Command codxs -All -ErrorAction SilentlyContinue){
        if($command.CommandType -ne 'Application' -or $command.Source -ne "$wingetHome\Links\codxs.exe"){
            throw 'Another codxs command exists. Check Get-Command codxs -All.'
        }
    }
    $userData=Join-Path $env:LOCALAPPDATA 'codxs\WinGet'
    $pin=Join-Path $userData 'native.txt'
    Set-CodXSNative $pin (Find-CodXSNative $Native $pin)
    Write-Host 'Codex CLI path verified. Manage CodXS with WinGet.'
    return
}
if(!$Rollback -and !$Uninstall -and (([IO.File]::Exists("$wingetHome\Links\codxs.exe")) -or
   (Get-ChildItem -LiteralPath "$wingetHome\Packages" -Directory -Filter 'PReeSny.CodXS_*' -ErrorAction SilentlyContinue |
        Where-Object {[IO.File]::Exists("$($_.FullName)\codxs.exe")}))){
    throw 'CodXS is managed by WinGet. Use winget upgrade --id PReeSny.CodXS -e.'
}

if($ScoopPersist){
    if([IO.File]::Exists($exe) -or [IO.File]::Exists($admin)){
        throw 'Uninstall the PowerShell copy of CodXS before installing with Scoop.'
    }
    $saved=Join-Path "$ScoopPersist/share/codxs" 'native.txt'
    $Native=Find-CodXSNative $Native $saved
    if(![IO.File]::Exists($saved) -and [IO.Directory]::Exists("$ScoopPersist/share")){
        throw 'Incomplete Scoop data. Check the persisted native.txt before retrying.'
    } elseif(![IO.File]::Exists($saved)){
        $null=[IO.Directory]::CreateDirectory("$PSScriptRoot/share/codxs")
        Set-CodXSNative "$PSScriptRoot/share/codxs/native.txt" $Native
    }
    $null=[IO.Directory]::CreateDirectory("$PSScriptRoot/bin")
    [IO.File]::Move("$PSScriptRoot/codxs.exe","$PSScriptRoot/bin/codxs.exe")
    if([IO.File]::Exists($saved)){Set-CodXSNative $saved $Native}
    return
}

if($Rollback -or $Uninstall){
    if(![IO.File]::Exists($admin)){throw 'No PowerShell installation found. For Scoop use scoop uninstall codxs.'}
    if($Rollback){
        Invoke-CodXSAdmin $admin rollback
        Write-Host 'Rollback complete. Run codxs.'
    } else {
        Invoke-CodXSAdmin $admin uninstall
        Write-Host 'CodXS removed. Your data and the shared bin directory were kept.'
    }
    return
}

if(Test-Path -LiteralPath "$scoopHome/apps/codxs/current"){throw 'CodXS is managed by Scoop. Use scoop update codxs.'}
foreach($command in Get-Command codxs -All -ErrorAction SilentlyContinue){
    if($command.CommandType -ne 'Application' -or $command.Source -ne $exe){
        throw 'Another codxs command exists. Check Get-Command codxs -All before installing.'
    }
}
$installed=[IO.File]::Exists($exe)
$recovering=[IO.Directory]::Exists("$data/.admin-pending")
if($recovering){$installed=[IO.File]::Exists("$data/.admin-pending/0")}
if(!$recovering -and ($installed -ne [IO.File]::Exists($admin) -or ($installed -and ![IO.File]::Exists($runner)))){
    throw 'Incomplete or unrelated installation. Check the existing bin directory.'
}
if($Update -and !$installed -and !$recovering){throw 'No PowerShell installation found. Run without -Update first.'}
$explicitNative=[bool]$Native
$Native=Find-CodXSNative $Native $runner
if($installed -and !$recovering -and $explicitNative -and !$Update -and !$Version -and !$Prerelease -and !$Repository){
    Repair-CodXSNative
    return
}
if(!$Repository -and ($Version -or $Prerelease -or ![IO.File]::Exists("$PSScriptRoot/codxs.exe"))){
    $Repository='PReeSny/CodXS'
}
$temp=$null
$changedPath=$false
$oldProtocol=[Net.ServicePointManager]::SecurityProtocol
try {
    $folder=$PSScriptRoot
    if($Repository){
        if($PSVersionTable.PSVersion.Major -eq 5){
            [Net.ServicePointManager]::SecurityProtocol=$oldProtocol -bor [Net.SecurityProtocolType]::Tls12
        }
        $temp=Join-Path ([IO.Path]::GetTempPath()) ('codxs-setup-'+[guid]::NewGuid())
        $null=[IO.Directory]::CreateDirectory($temp)
        $folder=Save-CodXSRelease $temp
    } elseif(![IO.File]::Exists("$folder/codxs.exe")){
        throw 'Specify -Repository OWNER/REPO or run install.ps1 from an extracted release.'
    }
    $binary=Join-Path $folder 'codxs.exe'
    $script=Join-Path $folder 'codxs-admin.ps1'
    $hash=Get-CodXSChecksum $folder 'codxs.exe'
    if((Get-FileHash -LiteralPath $binary).Hash -ne $hash -or
       (Get-FileHash -LiteralPath $script).Hash -ne (Get-CodXSChecksum $folder 'codxs-admin.ps1')){
        throw 'Package SHA-256 mismatch. Installation stopped.'
    }
    if($bin.Contains(';')){throw 'The installation path cannot contain a semicolon.'}
    $original=Get-CodXSUserPath
    if(!(Test-CodXSPath $original)){
        $newPath=if($original){"$original;$bin"}else{$bin}
        Set-CodXSUserPath $newPath
        $changedPath=$true
    }
    if(!$recovering -and $installed -and (Get-FileHash -LiteralPath $exe).Hash -eq $hash -and
       (Get-FileHash -LiteralPath $admin).Hash -eq (Get-FileHash -LiteralPath $script).Hash){
        Repair-CodXSNative
        Write-Host 'CodXS is already installed.'
    } else {
        $action=if($installed){'update'}else{'install'}
        Invoke-CodXSAdmin $script $action $binary $hash
    }
    if(!(Test-CodXSPath $env:Path)){$env:Path="$bin;$env:Path"}
    Write-Host 'Ready. Run codxs.'
} catch {
    if($changedPath -and (Get-CodXSUserPath) -ceq $newPath){Set-CodXSUserPath $original}
    throw
} finally {
    if($PSVersionTable.PSVersion.Major -eq 5){[Net.ServicePointManager]::SecurityProtocol=$oldProtocol}
    if($temp -and [IO.Path]::GetDirectoryName($temp) -eq [IO.Path]::GetTempPath().TrimEnd('\') -and
       [IO.Path]::GetFileName($temp) -match '^codxs-setup-[a-f0-9-]{36}$'){
        Remove-Item -LiteralPath $temp -Force -Recurse -ErrorAction SilentlyContinue
    }
}
