# Lets the debug app on a USB- (or wireless-) connected phone reach the backend on this PC.
# The phone's 127.0.0.1:8080 is forwarded to this PC's 127.0.0.1:8080, so the backend stays
# bound to localhost and nothing is opened on the network. Run it again after reconnecting
# the phone.
#
#   .\android\adb-reverse.ps1            # forward port 8080
#   .\android\adb-reverse.ps1 -Port 8081 # another port (the debug app's server field must match)

param([int]$Port = 8080)

$sdk = if ($env:ANDROID_HOME) { $env:ANDROID_HOME } else { Join-Path $env:LOCALAPPDATA 'Android\Sdk' }
$adb = Join-Path $sdk 'platform-tools\adb.exe'
if (-not (Test-Path $adb)) {
    Write-Error "adb not found at $adb. Install Android Studio (or the SDK platform-tools) first."
    exit 1
}

$devices = & $adb devices | Select-Object -Skip 1 | Where-Object { $_ -match '\tdevice$' }
if (-not $devices) {
    Write-Error 'No phone connected. Plug it in, turn on USB debugging, and accept the prompt on the phone.'
    exit 1
}

& $adb reverse "tcp:$Port" "tcp:$Port"
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Output "Forwarding phone 127.0.0.1:$Port to this PC's 127.0.0.1:$Port."
& $adb reverse --list
