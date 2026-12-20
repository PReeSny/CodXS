#requires -Version 7.2
param([string]$Binary="$PSScriptRoot/../bin/codxs-dev.exe")
$ErrorActionPreference='Stop'
& "$PSScriptRoot/require-windows-x64.ps1"
$root=Join-Path ([IO.Path]::GetTempPath()) ('CodXS teste ç '+[guid]::NewGuid())
$null=[IO.Directory]::CreateDirectory($root)
$Binary=(Get-Item -LiteralPath $Binary).FullName
$admin="$PSScriptRoot/codxs-admin.ps1"
$native="$root/codex.exe"
$hash=(Get-FileHash $Binary).Hash
$env:CODEX_HOME="$root/empty"
$env:OPENAI_API_KEY='test-secret-do-not-forward'
[IO.File]::WriteAllText("$root/main.go",'package main
import ("encoding/json";"os")
func main(){
 if len(os.Args)==2 && os.Args[1]=="--version" {os.Stdout.WriteString("codex-cli 0.0.1");return}
 if os.Getenv("OPENAI_API_KEY")!="" {os.Exit(88)}
 if os.Args[len(os.Args)-1]=="stream" {
  printlnJSON:=json.NewEncoder(os.Stdout)
  for _,kind:=range []string{"thread.started","turn.completed"} { printlnJSON.Encode(map[string]string{"type":kind}) }
  return
 }
 if os.Args[len(os.Args)-1]=="exit17" {os.Exit(17)}
 json.NewEncoder(os.Stdout).Encode(map[string]any{"home":os.Getenv("CODEX_HOME"),"args":os.Args[1:]})
}')
go build -o $native "$root/main.go"
if($LASTEXITCODE){throw 'fixture'}
$original=(Get-FileHash $native).Hash
function Invoke-AdminCheck($Action,[int]$Expected=0) {
    $r=& pwsh -NoProfile -NonInteractive -File $admin $Action -Root $root -Native $native -NativeDigest $original -Binary $Binary -Sha256 $hash | ConvertFrom-Json
    if($LASTEXITCODE -ne $Expected -or $r.code -ne $Expected -or $r.version -ne 1){throw "$Action $($r.error)"}
}
function Get-CodXSResult {
    $json=$null | & $exe --json @args
    if($LASTEXITCODE -or $json -match 'test-secret-do-not-forward'){throw "consumer $($args[0])"}
    $r=$json |ConvertFrom-Json
    if(!$r.ok -or $r.version -ne 1){throw 'envelope'}
    return $r.data
}
Invoke-AdminCheck install
$env:Path="$root/bin;$env:Path"
$exe=[IO.Path]::GetFullPath("$root/bin/codxs.exe")
if([IO.Path]::GetFullPath((Get-Command codxs -CommandType Application |Select-Object -First 1).Source) -ne $exe){throw 'PATH'}
$admin="$root/bin/codxs-admin.ps1"
Invoke-AdminCheck status
Invoke-AdminCheck rollback 1
if((Get-CodXSResult list).profiles.Count){throw 'not empty'}
foreach($n in 'alfa','beta','gama'){
    $null=Get-CodXSResult add $n
    $null=Get-CodXSResult workspace label $n 'Sample'
}
$null=Get-CodXSResult default alfa
$rows=(Get-CodXSResult list).profiles
if($rows.Count -ne 3 -or ($rows.id|Sort-Object -Unique).Count -ne 3){throw 'discovery'}
$defaultRun=$null | & $exe run --unmanaged -- exec fixture | Select-Object -Last 1 | ConvertFrom-Json
if($LASTEXITCODE -or $defaultRun.home -ne ($rows|Where-Object name -eq alfa).home){throw 'default workspace'}
$target=$rows|Where-Object name -eq beta
$id=$target.id
if(!$id -or !$target.home){throw 'identity'}
$null=Get-CodXSResult rename beta delta
$null=Get-CodXSResult rename gama beta
if(((Get-CodXSResult list).profiles|Where-Object id -eq $id).name -ne 'delta'){throw 'rename'}
$null=Get-CodXSResult effective --id $id
$null=Get-CodXSResult show --id $id
$null=Get-CodXSResult doctor
& {
    $name='codxs'
    $path=[IO.Path]::GetFullPath((Get-Command $name -CommandType Application -ErrorAction Stop).Source)
    if($path -ne [IO.Path]::GetFullPath("$root/bin/$name.exe") -or (Get-FileHash $path).Hash -ne $hash){throw 'PATH command'}
    $reply=& $path --json effective --id $id | ConvertFrom-Json
    if($LASTEXITCODE -or $reply.version -ne 1 -or !$reply.ok -or $reply.code -ne 0 -or $reply.data.id -cne $id){throw 'JSON v1'}
    $lines=@($null | & $path run --unmanaged --no-sharing --project $root --id $id -- exec --json stream)
    if($LASTEXITCODE -or $lines.Count -ne 3 -or $lines[0] -cne 'CodXS: unmanaged task (remote mode disabled or unsupported for this subcommand)' -or
       ($lines[1]|ConvertFrom-Json).type -cne 'thread.started' -or ($lines[2]|ConvertFrom-Json).type -cne 'turn.completed'){throw 'JSONL'}
    $null=$null | & $path run --unmanaged --id $id -- exit17 2>$null
    if($LASTEXITCODE -ne 17){throw 'child exit code'}
}
$null=Get-CodXSResult limits --all
foreach($op in 'open','run'){
    $flags=if($op -eq 'run'){@('run','--unmanaged','--id',$id,'--')}else{@('open','--id',$id)}
    $data=$null | & $exe @flags exec 'two words' |Select-Object -Last 1 |ConvertFrom-Json
    if($LASTEXITCODE -or $data.home -ne $target.home -or $data.args[-1] -ne 'two words'){throw "routing $op"}
    $null=$null | & $exe $op --id absent 2>$null
    if($LASTEXITCODE -ne 1){throw "fallback $op"}
}
$data=$null | & $exe run --unmanaged --no-sharing --id $id -- exec 'two words' --no-sharing | Select-Object -Last 1 | ConvertFrom-Json
if($LASTEXITCODE -or $data.home -ne $target.home -or ($data.args -join '|') -ne 'exec|two words|--no-sharing'){throw 'isolated routing'}
$null=$null | & $exe run --unmanaged --id $id -- exit17 2>$null
if($LASTEXITCODE -ne 17){throw 'child exit code'}
$null=$null | & $exe run --unmanaged --id $id --id $rows[0].id -- exec 2>$null
if($LASTEXITCODE -ne 2){throw 'multiple ID arguments'}
$failure=& $exe --json limits --id absent 2>$null |ConvertFrom-Json
if($LASTEXITCODE -ne 1 -or $failure.ok -or !$failure.error){throw 'unknown ID'}
$hash='0'*64
Invoke-AdminCheck update 1
$hash=(Get-FileHash $Binary).Hash
$next="$root/next.exe"
[IO.File]::Copy($Binary,$next)
[IO.File]::AppendAllText($next,'test')
$Binary=$next
$hash=(Get-FileHash $Binary).Hash
Invoke-AdminCheck update
if((Get-FileHash $exe).Hash -ne $hash){throw 'update'}
Invoke-AdminCheck rollback
if((Get-FileHash $exe).Hash -eq $hash){throw 'rollback'}
$null=Get-CodXSResult show --id $id
Invoke-AdminCheck uninstall
if((Get-ChildItem "$root/bin").Count -or !(Test-Path "$root/share/codxs/registry/config.json") -or (Get-FileHash $native).Hash -ne $original){throw 'uninstall'}
'PASS isolated install, PATH, v1 consumer, execution, update, rollback and uninstall'
