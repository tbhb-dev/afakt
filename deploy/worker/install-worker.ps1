# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
#Requires -RunAsAdministrator

param([Parameter(Mandatory)][pscredential]$Credential)

$ErrorActionPreference = 'Stop'
$name = 'afakt-worker'
$root = Join-Path $env:ProgramData 'afakt'
$wrapper = Join-Path $root "$name.exe"
$log = Join-Path $root 'logs'
New-Item -ItemType Directory -Force -Path $log | Out-Null

# WinSW reads the matching XML beside its executable.
[xml]$config = @'
<service>
  <id>afakt-worker</id>
  <name>Afakt worker</name>
  <executable>%BASE%\afakt.exe</executable>
  <arguments>worker</arguments>
  <logpath>%BASE%\logs</logpath>
  <log mode="append"/>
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
