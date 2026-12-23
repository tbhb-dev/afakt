# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
#Requires -RunAsAdministrator

param(
    [Parameter(Mandatory)][pscredential]$Credential,
    [switch]$PrepareOnly
)

$ErrorActionPreference = 'Stop'
$name = 'afakt-worker'
$root = Join-Path $env:ProgramData 'afakt'
$wrapper = Join-Path $root "$name.exe"
$log = Join-Path $root 'logs'
$operator = $Credential.UserName
New-Item -ItemType Directory -Force -Path $root | Out-Null
# Use well-known SIDs for SYSTEM and Administrators on localized installations.
icacls.exe $root /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' "${operator}:(OI)(CI)RX"
if ($LASTEXITCODE) { throw 'Cannot protect the service directory' }
# Clients open the system file by name without listing the service directory.
$systemFile = Join-Path $root 'config.toml'
if (-not (Test-Path -LiteralPath $systemFile -PathType Leaf)) {
    New-Item -ItemType File -Path $systemFile | Out-Null
}
icacls.exe $systemFile /grant:r '*S-1-5-32-545:R'
if ($LASTEXITCODE) { throw 'Cannot grant system configuration access' }
New-Item -ItemType Directory -Force -Path $log | Out-Null
icacls.exe $log /grant:r "${operator}:(OI)(CI)M"
if ($LASTEXITCODE) { throw 'Cannot grant log access' }
$bin = Join-Path $root 'bin'
New-Item -ItemType Directory -Force -Path $bin | Out-Null
icacls.exe $bin /grant:r "${operator}:(OI)(CI)M"
if ($LASTEXITCODE) { throw 'Cannot grant update access' }
if ($PrepareOnly) { return }

# https://github.com/winsw/winsw/releases/tag/v2.15.0 (WinSW-x64.exe)
$expected = '224bc2a25e9a7897cd465fa77e1e042d8fe317e48ab45c6f8ae1f15452f8f99a'
if ((Get-FileHash -LiteralPath $wrapper -Algorithm SHA256).Hash -ne $expected) {
    throw 'Expected WinSW-x64.exe v2.15.0. Check the download before installing.'
}

# WinSW reads the matching XML beside its executable.
[xml]$config = @'
<service>
  <id>afakt-worker</id>
  <name>Afakt worker</name>
  <!-- WinSW reports exit 0 as a service stop. Signal failure on any worker exit. -->
  <workingdirectory>%BASE%</workingdirectory>
  <executable>%SystemRoot%\System32\cmd.exe</executable>
  <arguments>/d /c .\bin\afakt.exe worker &amp; exit /b 1</arguments>
  <!-- WinSW sends Ctrl+C, then ends the worker after this. It gives its jobs 55 seconds. -->
  <stoptimeout>90 sec</stoptimeout>
  <logpath>%BASE%\logs</logpath>
  <log mode="roll-by-size">
    <sizeThreshold>10240</sizeThreshold>
    <keepFiles>5</keepFiles>
  </log>
</service>
'@
foreach ($line in Get-Content -LiteralPath "$root\worker.env" -Encoding UTF8) {
    if ($line -cmatch '^(AFAKT_[A-Z0-9_]+)=(.*)$') {
        $entry = $config.CreateElement('env')
        $entry.SetAttribute('name', $Matches[1])
        $entry.SetAttribute('value', $Matches[2])
        [void]$config.service.AppendChild($entry)
    }
}
$config.Save("$root\$name.xml")
if (-not (Get-Service -Name $name -ErrorAction SilentlyContinue)) {
    New-Service -Name $name -DisplayName 'Afakt worker' -BinaryPathName ('"{0}"' -f $wrapper) -Credential $Credential -StartupType Automatic
}
sc.exe failure $name reset= 86400 actions= restart/10000
if ($LASTEXITCODE) { throw 'Cannot configure recovery' }
sc.exe failureflag $name 1
if ($LASTEXITCODE) { throw 'Cannot enable recovery for nonzero exits' }

# Grant status, dependent checks, start and stop on this service only. Preserve the audit ACL.
$sid = ([System.Security.Principal.NTAccount]$operator).Translate([System.Security.Principal.SecurityIdentifier])
$ace = "(A;;LCSWRPWP;;;$sid)"
$sddl = (sc.exe sdshow $name | Where-Object { $_ -match '^D:' })
if ($LASTEXITCODE -or !$sddl) { throw 'Cannot read service permissions' }
if (!$sddl.Contains($ace)) {
    $parts = $sddl -split '(?=S:)', 2
    sc.exe sdset $name ($parts[0] + $ace + $parts[1])
    if ($LASTEXITCODE) { throw 'Cannot grant worker restart access' }
}
Copy-Item "$PSScriptRoot\worker_update.py", "$PSScriptRoot\..\compose\server\update.py" -Destination $root
$python = (Get-Command python.exe -CommandType Application | Select-Object -First 1).Source
$action = New-ScheduledTaskAction -Execute $python -Argument ('"{0}\worker_update.py"' -f $root)
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(2) -RepetitionInterval (New-TimeSpan -Minutes 2)
Register-ScheduledTask -TaskName "$name-update" -Action $action -Trigger $trigger -Force `
    -User $operator -Password ($Credential.GetNetworkCredential().Password)
