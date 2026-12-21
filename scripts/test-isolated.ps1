#requires -Version 7.2
# Run only in a dedicated child process (pwsh -NoProfile -File).
param([Parameter(Mandatory)][string]$Job,[Parameter(Mandatory)][string]$Lab)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$Lab=(Resolve-Path -LiteralPath $Lab).Path
if((Get-Item -LiteralPath $Lab).LinkType){throw 'Use a local lab directory'}
$root=Join-Path $Lab ("isolated-"+[guid]::NewGuid())
$null=[IO.Directory]::CreateDirectory($root)
$repo=(Resolve-Path "$PSScriptRoot/..").Path
Set-Location $repo
$env:GOPROXY='off'
$bootstrap=(Get-Command go.exe -CommandType Application|Select-Object -First 1).Source
$goRoot=& $bootstrap env GOROOT
$go="$goRoot\bin\go.exe"
$mod=& $bootstrap env GOMODCACHE
$py=(Get-Command python.exe -CommandType Application|Select-Object -First 1).Source
$git=(Get-Command git.exe -CommandType Application|Select-Object -First 1).Source
$pwsh="$PSHOME\pwsh.exe"
$dirs=@("$goRoot\bin",$PSHOME,(Split-Path $py),(Split-Path $git),"$env:SystemRoot\System32","$env:SystemRoot\System32\WindowsPowerShell\v1.0",$env:SystemRoot)
if($Job -eq 'race'){
 $cc=(Get-Command gcc.exe -CommandType Application -ErrorAction Stop|Select-Object -First 1).Source
 $dirs+=Split-Path $cc
}
if($MyInvocation.InvocationName -eq '.' -or [Environment]::GetCommandLineArgs() -notcontains '-File'){throw 'Use pwsh -NoProfile -File'}
foreach($var in Get-ChildItem Env:){
 if($var.Name -notin 'SystemRoot','windir','ComSpec','PATHEXT','OS','PROCESSOR_ARCHITECTURE','NUMBER_OF_PROCESSORS','ProgramFiles','ProgramFiles(x86)','ProgramW6432','SystemDrive','ProgramData','CommonProgramFiles'){Remove-Item "Env:$($var.Name)"}
}
$env:PATH=$dirs -join ';'
$env:USERPROFILE=$root;$env:HOME=$root;$env:APPDATA="$root\roaming";$env:LOCALAPPDATA="$root\local";$env:TEMP="$root\tmp";$env:TMP=$env:TEMP
$env:CODEX_HOME="$root\empty";$env:CODXS_HOME="$root\registry";$env:CODXS_CATALOG_HOME="$root\catalog";$env:CODXS_PROFILES_HOME="$root\profiles";$env:CODXS_CODEX_BIN="$root\absent\codex.exe"
$env:SCOOP="$root\scoop";$env:XDG_CONFIG_HOME="$root\xdg";$env:GOTOOLCHAIN='local';$env:GOPROXY='off';$env:GOENV='off'
$env:GOMODCACHE=$mod;$env:GOCACHE="$Lab\build-cache"
$env:PYTHONUTF8=1
$env:GOMAXPROCS=4
foreach($dir in $env:TEMP,$env:APPDATA,$env:LOCALAPPDATA,$env:CODEX_HOME){$null=[IO.Directory]::CreateDirectory($dir)}
if($env:PATH -ne ($dirs -join ';') -or $env:CODXS_ACTIVE_HOME -or $env:OPENAI_API_KEY){throw 'Unsafe inherited environment'}
foreach($name in 'codxs','codex','codex.exe','codxs.exe','codex.cmd'){
 if(Get-Command $name -ErrorAction SilentlyContinue){throw "Unexpected command $name"}
}
foreach($n in 'USERPROFILE','HOME','APPDATA','LOCALAPPDATA','CODEX_HOME','CODXS_HOME','CODXS_CATALOG_HOME','CODXS_PROFILES_HOME','CODXS_CODEX_BIN'){
 if(!([IO.Path]::GetFullPath([Environment]::GetEnvironmentVariable($n))+'\').StartsWith($root+'\')){throw "Unsafe $n"}
}
if((Get-Item $root).LinkType -or (Test-Path $env:CODXS_CODEX_BIN)){throw 'unexpected filesystem'}
& "$repo\scripts\require-windows-x64.ps1"
"PASS isolated $Job $root" |Tee-Object -Append "$Lab\isolation-$Job.log"
if($Job -in 'admin','package'){
 $binary=Get-Item -LiteralPath "$Lab\bin\codxs-dev.exe"
 if($binary.LinkType -or $binary.Directory.LinkType){throw 'Unsafe binary path'}
}
switch($Job){
 'preflight' {& $go version}
 'race' {$env:CGO_ENABLED='1'; & $go test -race ./...}
 'fuzz' {
 foreach($case in 'session/DecodeObject','session/SafeRelative','config/ValidateProfileName'){
 $pkg,$name=$case.Split('/')
 & $go test "./internal/$pkg" -run '^$' -fuzz "^Fuzz${name}$" -fuzztime 10s
 }
 }
 'window' {
 $env:CODXS_TEST_NEW_CONSOLE='1'
 & $go test ./internal/tui -count=1 -run '^TestIsolatedWindow$' -v
 }
 'frames' {
 $env:CODXS_TEST_FRAMES="$Lab/frames"
 $null=[IO.Directory]::CreateDirectory($env:CODXS_TEST_FRAMES)
 & $go test ./internal/tui -count=1 -run '^TestSetupDiscovery$'
 }
 'suite' {& $go test -p 2 -count=1 -cover ./...}
 'vet' {& $go vet ./...}
 'admin' {& $pwsh -NoProfile -File "$repo\scripts\test-codxs-admin.ps1" -Binary "$Lab\bin\codxs-dev.exe"}
 'recovery' {& $pwsh -NoProfile -File "$repo\scripts\test-admin-recovery.ps1"}
 'terminal' {& $py -B scripts/test-terminal.py}
 'build' {& $go build -trimpath -o "$Lab\bin\codxs-dev.exe" ./cmd/codxs}
 'package' {& $py -B scripts/package.py "$Lab\bin\codxs-dev.exe" "$Lab\release"}
 'release' {& $py -B scripts/test-release.py "$Lab\release"}
 'scoop' {& $pwsh -NoProfile -File "$repo\scripts\test-scoop.ps1" -Dist "$Lab\release" -Version 0.8.0-rc.4}
 default {throw 'Unknown test'}
}
