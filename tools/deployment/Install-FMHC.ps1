# Standalone FMHC deployment helper. PowerShell 5.1+; Windows OpenSSH client.
[CmdletBinding()]
param(
    [string]$Base = 'C:\FMHC-Deployment',
    [string]$Target = $env:FMHC_TARGET,
    [string]$Key = (Join-Path $env:USERPROFILE '.ssh\fmhc_deployment'),
    [string]$Mount = '/mnt/meshmonitor',
    [string]$Uuid = $env:FMHC_UUID,
    [string]$Package,
    [string]$Branch,
    [string]$Version,
    [switch]$LocalOnly,
    [switch]$ValidateOnly
)
$ErrorActionPreference = 'Stop'
$sshOptions = @('-i', $key, '-o', 'IdentitiesOnly=yes', '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=yes', '-o', 'ConnectTimeout=15', '-o', 'ServerAliveInterval=15', '-o', 'ServerAliveCountMax=3')
$packages = Join-Path $base 'Paket'
$logs = Join-Path $base 'Logs'
$backups = Join-Path $base 'Backups'
New-Item -ItemType Directory -Force -Path $packages,$logs,$backups | Out-Null
$log = Join-Path $logs ('deployment-'+(Get-Date -Format 'yyyyMMdd-HHmmss')+'.log')
$work = Join-Path ([IO.Path]::GetTempPath()) ('fmhc-'+[guid]::NewGuid().ToString('N'))
$mutexName = if ($env:OS -eq 'Windows_NT') {'Local\FMHCDeployment'} else {'FMHCDeployment'}
$mutex = [Threading.Mutex]::new($false,$mutexName)
$locked = $false
$stoppedForBackup = $false
$startedUpgrade = $false
$wasRunning = $false
function Note([string]$s) { $line = "$(Get-Date -Format o) $s"; Write-Host $line; Add-Content -LiteralPath $log -Value $line }
function Remote([string]$cmd) {
    # Send shell source via stdin, not Windows PowerShell native argument quoting.
    # Strip CR from the Windows pipeline before ash interprets the script.
    $cmd | & ssh.exe @sshOptions $target "tr -d '\015' | /bin/ash"
    if ($LASTEXITCODE -ne 0) { throw "SSH command failed (exit $LASTEXITCODE)." }
}
function Unzip([string]$zip,[string]$dest) {
    $z = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        $seen = @{}; $total = 0L
        foreach ($e in $z.Entries) {
            $n = $e.FullName
            if ($n -notmatch '^[A-Za-z0-9_. /-]+$' -or $n.StartsWith('/') -or ($n.Split('/') -contains '..') -or ($n.Split('/') -contains '.')) { throw 'Unsafe ZIP entry' }
            if ($seen.ContainsKey($n)) { throw 'Duplicate ZIP entry' }; $seen[$n]=1
            $total += $e.Length; if ($total -gt 536870912) { throw 'ZIP exceeds 512 MiB limit' }
        }
    } finally { $z.Dispose() }
    [IO.Compression.ZipFile]::ExtractToDirectory($zip,$dest)
}
# Inspect only archive metadata during discovery; do not extract or hash every
# historical package. A malformed newer/unknown candidate is never bypassed.
function ZipMetadata($z,[bool]$allowContainer=$true) {
    if ($z.Entries.Count -gt 4096) { throw 'ZIP entry count exceeds limit' }
    $entries = @($z.Entries | Where-Object { !$_.FullName.EndsWith('/') })
    $names = @($entries | ForEach-Object { $_.FullName })
    if (@($names | Sort-Object -Unique).Count -ne $names.Count) { throw 'Duplicate ZIP entries' }
    $inner = @($entries | Where-Object { $_.FullName -match '\.zip$' })
    $meta = @($entries | Where-Object { $_.FullName -eq 'BUILD-INFO.json' })
    if ($meta.Count -eq 1 -and $inner.Count -eq 0) {
        if ($meta[0].Length -gt 65536) { throw 'Oversized build metadata' }
        $reader = [IO.StreamReader]::new($meta[0].Open())
        try { $m = $reader.ReadToEnd() | ConvertFrom-Json } finally { $reader.Dispose() }
        if ($m.goos -ne 'linux' -or $m.goarch -ne 'mips' -or $m.gomips -ne 'softfloat' -or $m.cgo_enabled -ne $false -or
            $m.version -notmatch '^\d+\.\d+\.\d+$' -or $m.source_commit -notmatch '^[a-f0-9]{40}$' -or
            [string]$m.checkpoint -notmatch '^\d+$') { throw 'Invalid OpenWrt MIPS softfloat metadata' }
        return [pscustomobject]@{Version=[version]$m.version; CP=[int]$m.checkpoint; Commit=$m.source_commit; Arch=$m.goarch; Inner=$null}
    }
    if (!$allowContainer -or $meta.Count -ne 0 -or $inner.Count -ne 1 -or $inner[0].FullName -match '/' -or
        @($names | Where-Object { $_ -ne $inner[0].FullName -and $_ -ne 'SHA256SUMS.txt' }).Count -ne 0 -or
        $inner[0].Length -gt 67108864) { throw 'Unsupported or mixed ZIP container' }
    $memory = New-Object IO.MemoryStream
    $stream = $inner[0].Open()
    try {
        $stream.CopyTo($memory); $memory.Position=0
        $nested = [IO.Compression.ZipArchive]::new($memory,[IO.Compression.ZipArchiveMode]::Read,$true)
        try { $p = ZipMetadata $nested $false } finally { $nested.Dispose() }
        if ($p.Inner) { throw 'More than one ZIP nesting level' }
        $p.Inner=$inner[0].FullName; return $p
    } finally { $stream.Dispose(); $memory.Dispose() }
}
function InspectPackage([string]$path) {
    $z=[IO.Compression.ZipFile]::OpenRead($path)
    try { $p=ZipMetadata $z } finally { $z.Dispose() }
    $p | Add-Member -NotePropertyName Origin -NotePropertyValue $path
    return $p
}
function ValidatePackage($p,[string]$dest) {
    $zip=$p.Origin
    if ($p.Inner) {
        $outer=Join-Path $work ([guid]::NewGuid().ToString('N'))
        Unzip $zip $outer
        $zip=Join-Path $outer $p.Inner
        $manifest=Join-Path $outer 'SHA256SUMS.txt'
        if (Test-Path -LiteralPath $manifest) {
            $pattern='^([a-fA-F0-9]{64})\s+\*?'+[regex]::Escape($p.Inner)+'$'
            $lines=@(Get-Content -LiteralPath $manifest | Where-Object { $_ -match $pattern })
            if ($lines.Count -ne 1 -or ($lines[0] -split '\s+')[0] -ne (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash) { throw 'Inner ZIP checksum mismatch or missing' }
        }
    }
    Unzip $zip $dest
    $required=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json','README-OpenWrt.txt','CHANGELOG.md','LICENSE','THIRD-PARTY-NOTICES.txt','SHA256SUMS.txt')
    foreach ($n in $required) { if (!(Test-Path -LiteralPath (Join-Path $dest $n) -PathType Leaf)) { throw "Required package file missing: $n" } }
    $seen=@{}
    foreach ($line in Get-Content -LiteralPath (Join-Path $dest 'SHA256SUMS.txt')) {
        if ($line -notmatch '^([a-fA-F0-9]{64})  ([A-Za-z0-9_. /-]+)$') { throw 'Invalid SHA256SUMS entry' }
        $digest=$Matches[1];$name=$Matches[2]
        if ($name.StartsWith('/') -or ($name.Split('/') -contains '..') -or ($name.Split('/') -contains '.') -or $name -eq 'SHA256SUMS.txt' -or $seen.ContainsKey($name)) { throw 'Unsafe or duplicate SHA256SUMS entry' }
        $seen[$name]=$true
        $path=Join-Path $dest $name
        if (!(Test-Path -LiteralPath $path -PathType Leaf) -or (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $digest) { throw "Package checksum mismatch: $name" }
    }
    foreach ($f in Get-ChildItem -LiteralPath $dest -Recurse -File -Force) {
        $name=$f.FullName.Substring($dest.Length+1).Replace('\','/')
        if ($name -eq 'SHA256SUMS.txt') { continue }
        if (!$seen.ContainsKey($name) -or ($name -notin $required -and !$name.StartsWith('licenses/')) -or $name.EndsWith('.zip')) { throw "Unlisted or unsupported package entry: $name" }
    }
    $b=[IO.File]::ReadAllBytes((Join-Path $dest 'fmhc'))
    if ($b.Length -lt 52 -or $b[0] -ne 127 -or $b[1] -ne 69 -or $b[2] -ne 76 -or $b[3] -ne 70 -or $b[4] -ne 1 -or $b[5] -ne 2 -or $b[18] -ne 0 -or $b[19] -ne 8) { throw 'Not an ELF32 big-endian MIPS binary' }
    $m=Get-Content -Raw -LiteralPath (Join-Path $dest 'BUILD-INFO.json')|ConvertFrom-Json
    if ([version]$m.version -ne $p.Version -or [int]$m.checkpoint -ne $p.CP -or $m.source_commit -ne $p.Commit) { throw 'Package changed after inspection' }
    $p | Add-Member -NotePropertyName Dir -NotePropertyValue $dest
    $p | Add-Member -NotePropertyName Hash -NotePropertyValue (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    Note "Package validated: $($p.Version) CP$($p.CP), $($p.Commit), $($seen.Count) checksums, SHA256 $($p.Hash)"
}

function Get-GitHubPackage {
    $api='https://api.github.com/repos/SaschaP1980/FRITZ-Mesh-Health-Center'
    $raw='https://raw.githubusercontent.com/SaschaP1980/FRITZ-Mesh-Health-Center'
    $headers=@{'User-Agent'='FMHC-Updater';Accept='application/vnd.github+json'}
    if ($env:FMHC_GITHUB_TOKEN) { $headers.Authorization='Bearer '+$env:FMHC_GITHUB_TOKEN }
    $branches=@()
    for ($page=1;$page -le 100;$page++) {
        $batch=@(Invoke-RestMethod -Uri "$api/branches?per_page=100&page=$page" -Headers $headers -TimeoutSec 30)
        $branches+= $batch
        if ($batch.Count -lt 100) { break }
        if ($page -eq 100) { throw 'Branch enumeration limit reached' }
    }
    if ($Branch) { $branches=@($branches | Where-Object {$_.name -ceq $Branch}) }
    if (!$branches.Count) { throw 'No matching branches' }
    $found=@()
    foreach ($b in $branches) {
        $sha=$b.commit.sha
        if ($sha -notmatch '^[a-f0-9]{40}(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    if (!$Package -and !$LocalOnly) { $Package=Get-GitHubPackage }
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() }) { throw 'Invalid branch commit' }
        $tree=Invoke-RestMethod -Uri "$api/git/trees/$sha" -Headers $headers -TimeoutSec 30
        if ($tree.truncated) { throw 'Incomplete tree' }
        $v=@($tree.tree | Where-Object {$_.path -ceq 'versions' -and $_.type -eq 'tree'})
        if (!$v.Count) { continue }
        $vt=Invoke-RestMethod -Uri "$api/git/trees/$($v[0].sha)?recursive=1" -Headers $headers -TimeoutSec 30
        if ($vt.truncated) { throw 'Incomplete versions tree' }
        foreach ($entry in $vt.tree) {
            if ($entry.path -notmatch '^v(\d+\.\d+\.\d+)/BUILD-MANIFEST\.json(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() }) { continue }
            $ver=[version]$Matches[1]
            if ($Version -and $ver -ne [version]$Version) { continue }
            $m=Invoke-RestMethod -Uri "$raw/$sha/versions/$($entry.path)" -TimeoutSec 30
            if ($m.version -ne $ver.ToString() -or [string]$m.checkpoint -notmatch '^\d+(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() } -or $m.source_commit -notmatch '^[a-f0-9]{40}(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() } -or [string]$m.ci_run_id -notmatch '^\d+(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() }) { throw 'Invalid build manifest' }
            if ($m.ci_status -notmatch '^success(?: \(3/3\))?(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() }) { continue }
            $p=@($m.products | Where-Object {$_.target -eq 'openwrt-mips-softfloat'})
            if ($p.Count -ne 1) { throw 'Missing or ambiguous OpenWrt product' }
            $name="fritz-mesh-health-center-v$ver-openwrt-mips-softfloat.zip"
            if ($p[0].file -cne $name -or $p[0].sha256 -notmatch '^[a-fA-F0-9]{64}(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() } -or $p[0].size -le 0 -or $p[0].size -gt 536870912) { throw 'Invalid product metadata' }
            $found+= [pscustomobject]@{Version=$ver;CP=[int]$m.checkpoint;Commit=$m.source_commit;Run=$m.ci_run_id;Hash=$p[0].sha256;Size=$p[0].size;Name=$name;Ref=$sha;Branch=$b.name}
        }
    }
    if (!$found.Count) { throw 'No qualified GitHub package found' }
    $best=@($found | Sort-Object Version,CP -Descending)[0]
    $ties=@($found | Where-Object {$_.Version -eq $best.Version -and $_.CP -eq $best.CP})
    if (@($ties | ForEach-Object {$_.Commit+':'+$_.Hash+':'+$_.Run} | Sort-Object -Unique).Count -ne 1) { throw 'Conflicting GitHub builds; select a branch explicitly' }
    $run=Invoke-RestMethod -Uri "$api/actions/runs/$($best.Run)" -Headers $headers -TimeoutSec 30
    if ($run.status -ne 'completed' -or $run.conclusion -ne 'success' -or $run.head_sha -ne $best.Commit) { throw 'CI provenance not verified' }
    $dest=Join-Path $work $best.Name
    Note "Downloading $($best.Version) CP$($best.CP) from $($best.Branch) at $($best.Ref)"
    Invoke-WebRequest -UseBasicParsing -Uri "$raw/$($best.Ref)/versions/v$($best.Version)/$($best.Name)" -OutFile $dest -TimeoutSec 180
    if ((Get-Item -LiteralPath $dest).Length -ne $best.Size -or (Get-FileHash -LiteralPath $dest -Algorithm SHA256).Hash -ne $best.Hash) { throw 'GitHub archive integrity mismatch' }
    $meta=InspectPackage $dest
    if ($meta.Version -ne $best.Version -or $meta.CP -ne $best.CP -or $meta.Commit -ne $best.Commit) { throw 'Package provenance mismatch' }
    return $dest
}

try {
    $locked=$mutex.WaitOne(0); if (!$locked) { throw 'Deployment already running' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    New-Item -ItemType Directory -Path $work | Out-Null
    $files=if($Package){@(Get-Item -LiteralPath $Package)}else{@(Get-ChildItem -LiteralPath $packages -Filter '*.zip' -File | Where-Object { $_.Name -notmatch 'windows-x64' })}
    $candidates=@();$rejected=@()
    foreach ($zip in $files) {
        try {$candidates+=@(InspectPackage $zip.FullName)}
        catch {
            $version=$null
            if ($zip.Name -match '(?i)v(\d+\.\d+\.\d+)') { $version=[version]$Matches[1] }
            $rejected+=@([pscustomobject]@{Name=$zip.Name;Version=$version;Reason=$_.Exception.Message})
        }
    }
    if (!$candidates.Count) { throw ('No valid OpenWrt package metadata: '+($rejected|ConvertTo-Json -Compress)) }
    $sorted=@($candidates|Sort-Object Version,CP -Descending);$p=$sorted[0]
    foreach ($bad in $rejected) {
        if ($Package -or $null -eq $bad.Version -or $bad.Version -ge $p.Version) { throw "Cannot safely select newest package: $($bad.Name): $($bad.Reason)" }
        Note "Ignoring older invalid package: $($bad.Name): $($bad.Reason)"
    }
    $ties=@($sorted|Where-Object {$_.Version -eq $p.Version -and $_.CP -eq $p.CP})
    $i=0
    foreach($candidate in $ties) {
        $i++; ValidatePackage $candidate (Join-Path $work "selected-$i")
    }
    if (@($ties|ForEach-Object {$_.Commit+':'+$_.Hash}|Sort-Object -Unique).Count -ne 1) { throw 'Ambiguous newest build; select a specific package' }
    Note "Selected $($p.Version) CP$($p.CP), $($p.Commit), $($p.Origin)"
    if ($ValidateOnly) { Note 'VALIDATION_ONLY_PASS; no SSH or device changes'; return }
    if ($target -notmatch '^root@[A-Za-z0-9.-]+$' -or $mount -notmatch '^/mnt/[A-Za-z0-9_-]+$' -or $uuid -notmatch '^[a-fA-F0-9-]{36}$') { throw 'Specify Target, Mount and expected UUID explicitly' }
    Get-Command ssh.exe,scp.exe,tar.exe -ErrorAction Stop | Out-Null
    if (!(Test-Path -LiteralPath $key -PathType Leaf)) { throw 'FMHC SSH private key missing' }
    $release='fmhc-'+$p.Version+'-CP'+$p.CP+'-'+$p.Commit.Substring(0,12)
    # Read-only target inspection. Never accept unknown active version.
    $probe=Remote 'set -eu; uci get fmhc.main.mount; uci get fmhc.main.uuid; uci get fmhc.main.release; uname -m'
    if ($probe.Count -ne 4 -or $probe[0] -ne $mount -or $probe[1] -ne $uuid) { throw 'Unexpected target configuration' }
    $old=$probe[2]; if ($old -notmatch '^fmhc-(\d+\.\d+\.\d+)(?:-CP(\d+))?(?:-[a-f0-9]{12})?$') { throw 'Unknown active release naming; cannot establish upgrade order' }
    $ov=[version]$Matches[1]; $oc=0; if ($Matches[2]) { $oc=[int]$Matches[2] }
    if ($old -eq $release) { Note 'Identical release already configured; no changes'; return }
    if ($p.Version -lt $ov -or ($p.Version -eq $ov -and $p.CP -le $oc)) { throw 'Downgrade or ambiguous same-version upgrade refused' }
    $archMap=@{mips='mips';mipsel='mipsle';mips64='mips64';mips64el='mips64le';aarch64='arm64';x86_64='amd64';armv7l='arm'}
    if (!$archMap.ContainsKey($probe[3]) -or $archMap[$probe[3]] -ne $p.Arch) { throw 'Target architecture not verified' }
    Note "Current release: $old; new release: $release"
    Note 'Automatic upgrade selected; existing package and target checks remain mandatory.'
    $pre="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
[ ! -e "$m/$r" ] && [ ! -L "$m/$r" ]
mkdir "$m/$r"
'@
    Remote $pre
    $files=@('fmhc','fmhc.init','fmhc-service','install-service.sh','BUILD-INFO.json')
    $paths=@($files | ForEach-Object { Join-Path $p.Dir $_ })
    & scp.exe -O @sshOptions @paths "${target}:$mount/$release/"
    if ($LASTEXITCODE -ne 0) { throw 'Transfer failed; old service unchanged' }
    $checks=@($files | ForEach-Object { (Get-FileHash -LiteralPath (Join-Path $p.Dir $_)).Hash.ToLowerInvariant()+'  '+$_ }) -join "`n"
    $verify="set -eu`ncd '$mount/$release'`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`nchmod 700 fmhc`ncp '$mount/$old/fmhc.ini' fmhc.ini`nsh ./fmhc-service '$mount' '$uuid' '$release' --check"
    Remote $verify
    # Offline backup uses a unique uncompressed archive on USB: less CPU on
    # OpenWrt and no binary transfer through the PowerShell text pipeline.
    $backupName='fmhc-pre-'+$p.Version+'-'+[guid]::NewGuid().ToString('N')+'.tar'
    $remoteBackup="$mount/$backupName"
    $localBackup=Join-Path $backups $backupName
    $wasRunning=@(Remote 'if pidof fmhc >/dev/null; then echo running; else echo stopped; fi')[0] -eq 'running'
    $stoppedForBackup=$true
    Note 'Stopping FMHC for complete offline backup (data, keys, service and active release).'
    $backupScript="set -eu`nm='$mount'`nu='$uuid'`no='$old'`nb='$remoteBackup'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
umask 077
[ ! -e "$b" ] && [ ! -L "$b" ]
[ -d /etc/fmhc ] && [ -f /etc/config/fmhc ]
need="$(du -sk "$m/fmhc-data" "$m/$o" /etc/fmhc | awk '{n+=$1} END{print n}')"
free="$(df -k "$m" | awk 'END{print $4}')"
[ "$free" -gt "$((need + need / 5 + 10240))" ] || { echo "Insufficient USB space for offline backup" >&2; exit 1; }
tar -cf "$b" -C / "${m#/}/fmhc-data" "${m#/}/$o" etc/fmhc etc/config/fmhc etc/init.d/fmhc usr/libexec/fmhc-service
tar -tf "$b" >/dev/null
sha256sum "$b"
'@
    $result=@(Remote $backupScript)
    $hashLine=@($result | Where-Object { $_ -match '^[a-fA-F0-9]{64}\s+' })
    if ($hashLine.Count -ne 1) { throw 'Backup checksum missing or ambiguous' }
    $remoteHash=($hashLine[0] -split '\s+')[0]
    Note 'Downloading and verifying offline backup. FMHC remains stopped.'
    & scp.exe -O @sshOptions "${target}:$remoteBackup" "$localBackup.partial"
    if ($LASTEXITCODE -ne 0 -or (Get-FileHash -LiteralPath "$localBackup.partial" -Algorithm SHA256).Hash -ne $remoteHash) { throw 'Backup download failed or SHA256 mismatch' }
    & tar.exe -tf "$localBackup.partial" > $null
    if ($LASTEXITCODE -ne 0) { throw 'Local backup archive invalid' }
    Move-Item -LiteralPath "$localBackup.partial" -Destination $localBackup
    Set-Content -LiteralPath "$localBackup.sha256" -Encoding ASCII -Value "$remoteHash  $backupName"
    Note "VERIFIED OFFLINE BACKUP: $localBackup (SHA256 $remoteHash). Protect it: contains keys."
    # Do not delete the USB backup or perform an automatic data rollback.
    $script="set -eu`nm='$mount'`nu='$uuid'`nr='$release'`no='$old'`n" + @'
[ "$(uci get fmhc.main.release)" = "$o" ]
sh /usr/libexec/fmhc-service "$m" "$u" "$o" --check
cd "$m/$r"
'@ + "`ncat <<'FMHC_HASHES' | sha256sum -c -`n$checks`nFMHC_HASHES`n" + @'
chmod 700 fmhc
cp "$m/$o/fmhc.ini" fmhc.ini
sh ./fmhc-service "$m" "$u" "$r" --check
/etc/init.d/fmhc stop
n=0
while pidof fmhc >/dev/null; do
  n=$((n+1)); [ "$n" -lt 40 ] || exit 1; sleep 1
done
/etc/init.d/fmhc disable
sh ./install-service.sh "$m" "$u" --upgrade
/etc/init.d/fmhc enable
/etc/init.d/fmhc start
[ "$(uci get fmhc.main.release)" = "$r" ]
/etc/init.d/fmhc enabled
n=0
while :; do
  for p in $(pidof fmhc || true); do
    if [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ]; then
      sleep 5
      [ "$(readlink /proc/$p/exe)" = "$m/$r/fmhc" ] && /etc/init.d/fmhc status && exit 0
    fi
  done
  n=$((n+1)); [ "$n" -lt 60 ] || exit 1; sleep 2
done
'@
    Note 'Starting service upgrade. On failure inspect target; no automatic data rollback.'
    $startedUpgrade=$true
    Remote $script
    Note 'SERVICE_PROCESS_VERIFIED; autostart and executable path checked. WebUI/history/monitoring readiness NOT verified. Native acceptance required.'
} catch {
    Note ('FAILED: '+$_.Exception.Message)
    if ($stoppedForBackup -and !$startedUpgrade -and $wasRunning) {
        try {
            Remote ('set -eu; [ "$(uci get fmhc.main.release)" = "'+$old+'" ]; /etc/init.d/fmhc start')
            Note 'Old service start requested after pre-upgrade failure; verify status.'
        } catch { Note 'Could not restart old service; inspect target manually.' }
    }
    throw
}
finally { if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }; if ($locked) { $mutex.ReleaseMutex() }; $mutex.Dispose() }