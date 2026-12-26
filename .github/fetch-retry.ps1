# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Run the warm-up with the PowerShell runner's environment. On Windows,
# changing shells can change the bash.exe that Bazel uses and restart its server.
$PSNativeCommandUseErrorActionPreference = $false
$attempts = 3
for ($attempt = 1; $attempt -le $attempts; $attempt++) {
  bazel build --nobuild @args
  $status = $LASTEXITCODE
  if ($status -eq 0 -or $attempt -eq $attempts) { exit $status }
  Write-Output "::warning::bazel build --nobuild failed (attempt $attempt of $attempts, exit $status); retrying in 30s"
  Start-Sleep -Seconds 30
}
