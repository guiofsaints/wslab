# Installs the lifecycle event adapter (ops/gcp/env-poller.sh) as a Windows
# scheduled task on the operator device (WSLAB-P08, owner decision D2,
# 2026-12-10): one poll every five minutes while the operator is signed in,
# never two at once, each run bounded to 50 minutes. The task runs Git Bash
# in the engine checkout, a clean checkout of main that the poller keeps at
# origin/main.
#
#   powershell -File ops\gcp\env-poller-install.ps1 -Checkout C:\Workspace\WSLAB\p08\engine [-Bash <bash.exe>] [-EnvFile C:\Workspace\WSLAB\p08\tools\p08env.sh]
#   Unregister-ScheduledTask -TaskName wslab-env-poller      (uninstall)
#
# Without -Bash it takes Git for Windows' bash.exe from Git\bin or, where
# only that one is installed, Git\usr\bin under Program Files.
#
# The log is artifacts\private\gcp\env-poller.log in the checkout.
param(
  [Parameter(Mandatory = $true)][string]$Checkout,
  [string]$Bash = "",
  [string]$EnvFile = ""
)
$ErrorActionPreference = "Stop"
if (-not (Test-Path (Join-Path $Checkout "ops\gcp\env-poller.sh"))) { throw "$Checkout is not an wslab checkout" }
if (-not $Bash) {
  $Bash = @("Git\bin\bash.exe", "Git\usr\bin\bash.exe") | ForEach-Object { Join-Path $env:ProgramFiles $_ } |
    Where-Object { Test-Path $_ } | Select-Object -First 1
  if (-not $Bash) { throw "Git Bash not found under $env:ProgramFiles\Git; pass -Bash <bash.exe>" }
}
if (-not (Test-Path $Bash)) { throw "Git Bash not found at $Bash" }
New-Item -ItemType Directory -Force (Join-Path $Checkout "artifacts\private\gcp") | Out-Null
$source = if ($EnvFile) { "source '$($EnvFile -replace '\\', '/')' && " } else { "" }
$cmd = "${source}cd '$($Checkout -replace '\\', '/')' && export WSLAB_INFRA_WSL=`${WSLAB_INFRA_WSL:-Ubuntu} && ops/gcp/env-poller.sh >>artifacts/private/gcp/env-poller.log 2>&1"
$action = New-ScheduledTaskAction -Execute $Bash -Argument "-lc `"$cmd`"" -WorkingDirectory $Checkout
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5)
$settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Minutes 50) -StartWhenAvailable
Register-ScheduledTask -TaskName "wslab-env-poller" -Action $action -Trigger $trigger -Settings $settings `
  -Description "WSLAB lifecycle event adapter (ops/gcp/env-poller.sh)" -Force | Out-Null
Write-Output "wslab-env-poller installed: every 5 minutes in $Checkout"
