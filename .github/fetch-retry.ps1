# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Run in the same shell as the next Bazel command. On Windows, changing shells
# can change the path to Bash, causing Bazel to restart and discard analysis.
$PSNativeCommandUseErrorActionPreference = $false
$attempts = 3
for ($attempt = 1; $attempt -le $attempts; $attempt++) {
  bazel build --nobuild @args
  $status = $LASTEXITCODE
  if ($status -eq 0 -or $attempt -eq $attempts) { exit $status }
  Write-Output "::warning::Bazel warm-up attempt $attempt of $attempts exited $status. Retrying in 30 seconds."
  Start-Sleep -Seconds 30
}
