#requires -Version 7.2
$ErrorActionPreference='Stop'
& "$PSScriptRoot/require-windows-x64.ps1"
$root=Join-Path ([IO.Path]::GetTempPath()) ('codxs-recovery-'+[guid]::NewGuid())
$null=[IO.Directory]::CreateDirectory($root)
$admin="$PSScriptRoot/codxs-admin.ps1"
$fixture="$root/fault.ps1"
$exe="$root/bin/codxs.exe"
$data="$root/share/codxs"
$prev="$data/previous-codxs.exe"
$native="$root/codex.exe"
foreach($file in 'a','b','c','d','codex.exe'){[IO.File]::WriteAllText("$root/$file",$file)}
function Invoke-FixtureAdmin($Script,$Action,$File,$Expected=0) {
    $hash=(Get-FileHash "$root/$File").Hash
    $null=& pwsh -NoProfile -NonInteractive -File $Script $Action -Root $root -Native $native -NativeDigest (Get-FileHash $native).Hash -Binary "$root/$File" -Sha256 $hash
    if($LASTEXITCODE -ne $Expected){throw "$Action expected $Expected received $LASTEXITCODE"}
}
function Assert-Pair($Current,$Previous) {
    if([IO.File]::ReadAllText($exe) -ne $Current -or [IO.File]::ReadAllText($prev) -ne $Previous -or
       [IO.File]::ReadAllText("$prev.sha256") -ne (Get-FileHash $prev).Hash -or
       (Get-FileHash "$root/bin/codxs-admin.ps1").Hash -ne (Get-FileHash $admin).Hash -or
       (Test-Path "$data/.admin-pending")){throw 'inconsistent state'}
}
Invoke-FixtureAdmin $admin install a
Invoke-FixtureAdmin $admin update b
Assert-Pair b a
# Instrument only a private copy. No production fault switches.
$scriptText=[IO.File]::ReadAllText($admin)
$point='[IO.File]::Move($stage,$Target,$true)'
if(!$scriptText.Contains($point)){throw 'checkpoint missing'}
foreach($action in 'update','rollback'){
    foreach($i in 1..4){
        $fault=if($i -eq 3){'[Environment]::Exit(66)'}else{"throw 'fixture_failure'"}
        $inject=$point+'; $script:step++; if($script:step -eq '+$i+'){'+$fault+'}'
        [IO.File]::WriteAllText($fixture,$scriptText.Replace($point,$inject))
        if($i -eq 3){
            Invoke-FixtureAdmin $fixture $action c 66
            Invoke-FixtureAdmin $admin status a 1
            # The next mutation replays recovery before checking its preconditions.
            Invoke-FixtureAdmin $admin install a 1
        }else{Invoke-FixtureAdmin $fixture $action c 1}
        Assert-Pair b a
    }
}
$jobs=foreach($file in 'c','d'){
    $hash=(Get-FileHash "$root/$file").Hash
    $arguments="-NoProfile -NonInteractive -File "+[char]34+$admin+[char]34+" update -Root "+[char]34+$root+[char]34+" -Binary "+[char]34+"$root/$file"+[char]34+" -Sha256 $hash"
    Start-Process -FilePath "$PSHOME/pwsh.exe" -WindowStyle Hidden -ArgumentList $arguments -PassThru
}
foreach($job in $jobs){
    if(!$job.WaitForExit(45000) -or $job.ExitCode){throw 'concurrent update failed'}
    $job.Dispose()
}
$current=[IO.File]::ReadAllText($exe)
if($current -notin 'c','d'){throw 'unexpected winner'}
$other=if($current -eq 'c'){'d'}else{'c'}
Assert-Pair $current $other
Invoke-FixtureAdmin $admin rollback a
Assert-Pair $other $current
'PASS update/rollback fault checkpoints, interrupted recovery, concurrent updates and rollback'
