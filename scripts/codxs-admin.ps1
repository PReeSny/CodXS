#requires -Version 5.1
[CmdletBinding()]
param(
    [ValidateSet('install','status','update','rollback','uninstall')]
    [string]$Action='status',
    [string]$Binary, [string]$Sha256, [string]$Native, [string]$NativeDigest,
    [string]$Root=(Join-Path $HOME '.local'),
    [switch]$DryRun
)
$ErrorActionPreference='Stop'
$bin=Join-Path $Root 'bin'
$data=Join-Path $Root 'share/codxs'
$exe=Join-Path $bin 'codxs.exe'
$admin=Join-Path $bin 'codxs-admin.ps1'
$runner=Join-Path $data 'native.txt'
$previous=Join-Path $data 'previous-codxs.exe'

function Get-CodXSDigest([string]$Path) {
    if(Test-Path -LiteralPath $Path -PathType Leaf){return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash}
    return ''
}

$pending=Join-Path $data '.admin-pending'
$targets=@($exe,$admin,$previous,"$previous.sha256",$runner,"$runner.sha256")
$lock=$null

function Enter-CodXSLock {
    $path=Join-Path $data '.admin.lock'
    $timer=[Diagnostics.Stopwatch]::StartNew()
    do {
        try {return [IO.File]::Open($path,'OpenOrCreate','ReadWrite','None')}
        catch [IO.IOException] {
            if($timer.Elapsed.TotalSeconds -ge 30){throw 'installation_busy'}
            Start-Sleep -Milliseconds 50
        }
    } while($true)
}

function Set-CodXSFile([string]$Source,[string]$Target,[string]$Expected) {
    $stage="$Target.$([guid]::NewGuid()).tmp"
    try {
        [IO.File]::Copy($Source,$stage)
        if((Get-CodXSDigest $stage) -ne $Expected){throw 'copy_mismatch'}
        if($PSVersionTable.PSVersion.Major -ge 7){
            [IO.File]::Move($stage,$Target,$true)
        } elseif([IO.File]::Exists($Target)){
            # .NET Framework has no overwriting Move overload.
            [IO.File]::Replace($stage,$Target,"$stage.old")
            [IO.File]::Delete("$stage.old")
        } else {
            [IO.File]::Move($stage,$Target)
        }
    } finally { [IO.File]::Delete($stage) }
}

# Only private snapshots with these fixed file names are disposable.
function Clear-CodXSSnapshot([string]$Folder) {
    try {
        foreach($name in @('manifest','checksum','native','digest') + @(0..($targets.Count-1))){
            [IO.File]::Delete((Join-Path $Folder "$name"))
        }
        [IO.Directory]::Delete($Folder)
    } catch { [Console]::Error.WriteLine('CodXS: snapshot cleanup incomplete') }
}

function Start-CodXSSnapshot {
    $stage=Join-Path $data ('.admin-'+[guid]::NewGuid())
    $null=[IO.Directory]::CreateDirectory($stage)
    try {
        $hashes=@()
        for($i=0;$i -lt $targets.Count;$i++){
            $hash=Get-CodXSDigest $targets[$i]
            $hashes+=$hash
            if($hash){
                [IO.File]::Copy($targets[$i],"$stage/$i")
                if((Get-CodXSDigest "$stage/$i") -ne $hash){throw 'snapshot_mismatch'}
            }
        }
        [IO.File]::WriteAllText("$stage/manifest",(ConvertTo-Json -InputObject $hashes -Compress))
        [IO.Directory]::Move($stage,$pending)
    } catch { Clear-CodXSSnapshot $stage; throw }
}

function Complete-CodXSSnapshot {
    # Directory rename is the commit point. An interrupted restore is replayable.
    $done=Join-Path $data ('.admin-done-'+[guid]::NewGuid())
    [IO.Directory]::Move($pending,$done)
    Clear-CodXSSnapshot $done
}

function Restore-CodXSSnapshot {
    $hashes=ConvertFrom-Json -InputObject ([IO.File]::ReadAllText("$pending/manifest"))
    if($hashes -isnot [array] -or $hashes.Count -notin 5,$targets.Count){throw 'invalid_snapshot'}
    for($i=0;$i -lt $hashes.Count;$i++){
        if($hashes[$i] -isnot [string] -or $hashes[$i] -ne (Get-CodXSDigest "$pending/$i")){throw 'invalid_snapshot'}
    }
    for($i=0;$i -lt $hashes.Count;$i++){
        if((Get-CodXSDigest $targets[$i]) -eq $hashes[$i]){continue}
        if($hashes[$i]){Set-CodXSFile "$pending/$i" $targets[$i] $hashes[$i]}
        else{[IO.File]::Delete($targets[$i])}
    }
    Complete-CodXSSnapshot
}

function Install-CodXSBinary([string]$Source,[string]$Expected) {
    if($Expected -notmatch '^[0-9a-fA-F]{64}$' -or (Get-CodXSDigest $Source) -ne $Expected){throw 'hash_mismatch'}
    if($DryRun){return}
    Start-CodXSSnapshot
    try {
        if($Action -eq 'install' -or ($Action -eq 'update' -and $Native)){
            if($NativeDigest){
                if($NativeDigest -ne (Get-CodXSDigest $nativeFile.FullName)){throw 'native_changed'}
                [IO.File]::WriteAllText("$pending/digest",$NativeDigest)
                Set-CodXSFile "$pending/digest" "$runner.sha256" (Get-CodXSDigest "$pending/digest")
            }
            [IO.File]::WriteAllText("$pending/native",$nativeFile.FullName)
            Set-CodXSFile "$pending/native" $runner (Get-CodXSDigest "$pending/native")
        }
        Set-CodXSFile $Source $exe $Expected
        if($PSCommandPath -ne $admin){Set-CodXSFile $PSCommandPath $admin (Get-CodXSDigest $PSCommandPath)}
        if($Action -ne 'install'){
            $old=Get-CodXSDigest "$pending/0"
            [IO.File]::WriteAllText("$pending/checksum",$old)
            Set-CodXSFile "$pending/0" $previous $old
            Set-CodXSFile "$pending/checksum" "$previous.sha256" (Get-CodXSDigest "$pending/checksum")
        }
        Complete-CodXSSnapshot
    } catch { Restore-CodXSSnapshot; throw }
}

$result=[ordered]@{version=1;code=0;ok=$true;dry_run=[bool]$DryRun}
try {
    if([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT -or [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64'){throw 'unsupported_platform'}
    $mutating=!$DryRun -and $Action -ne 'status'
    if($mutating -and $Action -eq 'install'){$null=[IO.Directory]::CreateDirectory($data)}
    if(($mutating -and [IO.Directory]::Exists($data)) -or [IO.File]::Exists("$data/.admin.lock")){
        $lock=Enter-CodXSLock
    }
    if([IO.Directory]::Exists($pending)){
        if(!$mutating){throw 'recovery_required'}
        Restore-CodXSSnapshot
    }
    if($Action -eq 'install'){
        if((Test-Path -LiteralPath $exe) -or (Test-Path -LiteralPath $admin)){throw 'already_installed'}
        if($Sha256 -notmatch '^[a-f0-9]{64}$' -or (Get-CodXSDigest $Binary) -ne $Sha256){throw 'hash_mismatch'}
        $nativeFile=Get-Item -LiteralPath $Native
        if($nativeFile.Name -ne 'codex.exe' -or $nativeFile.PSIsContainer){throw 'invalid_native'}
        if(!$DryRun){
            $null=[IO.Directory]::CreateDirectory($bin)
        }
        Install-CodXSBinary $Binary $Sha256
    } elseif($Action -ne 'status'){
        if(!(Test-Path -LiteralPath $exe) -or !(Test-Path -LiteralPath $runner)){throw 'not_installed'}
        switch($Action){
            'update'{
                if($Native){
                    $nativeFile=Get-Item -LiteralPath $Native
                    if($nativeFile.Name -ne 'codex.exe' -or $nativeFile.PSIsContainer){throw 'invalid_native'}
                }
                Install-CodXSBinary $Binary $Sha256
            }
            'rollback'{
                if(!(Test-Path -LiteralPath $previous)){throw 'no_previous_binary'}
                Install-CodXSBinary $previous ([IO.File]::ReadAllText("$previous.sha256"))
            }
            'uninstall'{
                if(!$DryRun){
                    $saved=Join-Path $data ('removed-'+[guid]::NewGuid())
                    Start-CodXSSnapshot
                    try {
                        [IO.File]::Move($exe,"$saved.exe")
                        [IO.File]::Move($admin,"$saved.ps1")
                        Complete-CodXSSnapshot
                    } catch { Restore-CodXSSnapshot; throw }
                }
            }
        }
    }
    $result.data=@{action=$Action;installed=[bool](Get-CodXSDigest $exe);integrated=$false;sha256=(Get-CodXSDigest $exe);previous=(Get-CodXSDigest $previous)}
} catch {
    $result.code=1;$result.ok=$false
    $result.error=if($_.Exception.Message -cmatch '^[a-z_]+$'){$_.Exception.Message}else{'installation_failed'}
} finally { if($lock){$lock.Dispose()} }
$result|ConvertTo-Json -Compress
exit $result.code
