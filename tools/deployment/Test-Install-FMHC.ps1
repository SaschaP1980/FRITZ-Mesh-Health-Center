[CmdletBinding()]
param([switch]$Live)
$ErrorActionPreference='Stop'
$installer=Join-Path $PSScriptRoot 'Install-FMHC.ps1'
$tokens=$null; $errors=$null
$ast=[System.Management.Automation.Language.Parser]::ParseFile($installer,[ref]$tokens,[ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
$functions=@($ast.FindAll({param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst]},$false))
foreach ($name in @('Remote','Get-GitHubPackage','Get-GitHubCandidates','Select-GitHubCandidate','Confirm-GitHubCI','ValidatePackage')) {
    if (@($functions | Where-Object Name -eq $name).Count -ne 1) { throw "Missing or repeated function: $name" }
}
# Load only reviewed function definitions, never the main script/device path.
foreach ($name in @('Select-GitHubCandidate','Confirm-GitHubCI','Get-GitHubCandidates','Get-GitHubPackage')) {
    $fn=@($functions | Where-Object Name -eq $name)[0]
    . ([scriptblock]::Create($fn.Extent.Text))
}
function Assert($condition,[string]$message) { if (!$condition) { throw $message } }
function ExpectFailure([scriptblock]$action,[string]$match) {
    try { & $action; throw 'EXPECTED FAILURE DID NOT OCCUR' } catch { if ($_.Exception.Message -notlike "*$match*") { throw } }
}
function C([string]$v,[int]$cp,[string]$b,[string]$hash) {
    [pscustomobject]@{Version=[version]$v;CP=$cp;Branch=$b;Hash=$hash;Commit=('a'*40);Size=100;Run=123;RunNumber=45}
}
$a=C '0.9.17' 1 'main' ('a'*64)
$b=C '0.10.0' 1 'work/new' ('b'*64)
$c=C '0.10.0' 2 'work/newer' ('c'*64)
Assert ((Select-GitHubCandidate @($a,$b)).Branch -eq 'work/new') 'Numeric version ordering / non-main failure'
Assert ((Select-GitHubCandidate @($c,$b)).CP -eq 2) 'Checkpoint ordering failure'
$d=C '0.10.0' 2 'main' ('c'*64)
Assert ((Select-GitHubCandidate @($c,$d)).Branch -eq 'main') 'Identical duplicate preference failure'
$e=C '0.10.0' 2 'work/conflict' ('d'*64)
ExpectFailure {Select-GitHubCandidate @($c,$e)} 'Conflicting newest'
ExpectFailure {Select-GitHubCandidate @()} 'No CI-qualified'
$script:badCI=$false
function GitHubJson([string]$path) {
    if ($path -eq '/actions/runs/123') { return [pscustomobject]@{id=123;run_number=45;head_sha=('a'*40);path='.github/workflows/ci.yml';status='completed';conclusion='success'} }
    if ($path -like '/actions/runs/123/jobs*') {
        $jobs=@(foreach($name in @('test','package (openwrt-mips-softfloat)','package (windows-x64)')) { [pscustomobject]@{name=$name;status='completed';conclusion=$(if($script:badCI -and $name -eq 'test'){'failure'}else{'success'})} })
        return [pscustomobject]@{total_count=3;jobs=$jobs}
    }
    throw "Unexpected API path: $path"
}
Confirm-GitHubCI $c
$script:badCI=$true
ExpectFailure {Confirm-GitHubCI $c} 'Required CI job'
# No SSH executable or device identity is provided; ValidateOnly must return before either is needed.
$root=Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$archives=@(Get-ChildItem (Join-Path $root 'versions') -Recurse -Filter '*-openwrt-mips-softfloat.zip' -File -ErrorAction SilentlyContinue)
$temp=Join-Path ([IO.Path]::GetTempPath()) ('fmhc-deployment-test-'+[guid]::NewGuid().ToString('N'))
try {
    if ($archives.Count) {
        & $installer -Base $temp -Package $archives[0].FullName -ValidateOnly -Target 'not-a-device' -Uuid 'invalid'
        Write-Host 'Local real archive validation PASS'
    } else { Write-Host 'No repository archive available; local archive validation skipped' }
    if ($Live) {
        & $installer -Base $temp -ValidateOnly -Target 'not-a-device' -Uuid 'invalid'
        Write-Host 'Live automatic GitHub discovery and archive validation PASS'
    }
} finally { if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force } }
Write-Host 'Deployment resolver regression checks PASS'
