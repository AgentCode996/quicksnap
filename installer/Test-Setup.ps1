param([Parameter(Mandatory=$true)][ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'Version-Check.ps1')
$root = Split-Path -Parent $PSScriptRoot
$setup = Join-Path $root "dist\QuickSnap-v$Version-Windows-x64-Setup.exe"
$testDir = Join-Path $env:RUNNER_TEMP ("QuickSnap-installer-test-" + [Guid]::NewGuid().ToString('N'))
$backup = "$testDir.backup"
$marker = Join-Path $testDir 'keep-user-file.txt'
$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\{B8F5C0F7-06BA-45B0-AC24-71A79DFFD5E2}_is1'
$logs = @()
function Run-Install([string]$Stage) {
    $log = Join-Path $env:RUNNER_TEMP "$Stage-QuickSnap-setup.log"
    $script:logs += $log
    $p = Start-Process -FilePath $setup -ArgumentList @(
        '/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART','/SP-',
        "/DIR=`"$testDir`"", '/MERGETASKS="!startmenuicon,!desktopicon"', "/LOG=`"$log`""
    ) -Wait -PassThru
    if ($p.ExitCode -ne 0) {
        if (Test-Path $log) { Get-Content $log -Tail 100 }
        throw "$Stage installer failed: $($p.ExitCode)"
    }
    $installed = Join-Path $testDir 'QuickSnap.exe'
    if (!(Test-Path $installed) -or !(Test-Path (Join-Path $testDir 'LICENSE')) -or !(Test-Path (Join-Path $testDir 'NOTICE')) -or !(Test-Path (Join-Path $testDir 'third-party\Go-LICENSE'))) {
        throw "$Stage expected files missing"
    }
    if ((Get-FileHash $installed -Algorithm SHA256).Hash -ne (Get-FileHash (Join-Path $root 'QuickSnap.exe') -Algorithm SHA256).Hash) { throw "$Stage program hash mismatch" }
    Assert-ExactReleaseVersion -Actual (Get-Item $installed).VersionInfo.ProductVersion -Expected $Version -Label "$Stage installed application PE resource"
    $registration = Get-ItemProperty -LiteralPath $uninstallKey -ErrorAction Stop
    Assert-ExactReleaseVersion -Actual $registration.DisplayVersion -Expected $Version -Label "$Stage uninstaller registration"
    if (Test-Path (Join-Path $testDir 'ocr_payload.zip')) { throw 'Public package must not include OCR runtime' }
    if ((Get-FileHash (Join-Path $testDir 'LICENSE') -Algorithm SHA256).Hash.ToLower() -ne 'ffcca38841adb694b6f380647e15f17c446a4d1656fed51a1e2041d064c94cc8') { throw 'License text modified' }
}
try {
    Run-Install 'fresh'
    Set-Content -Path $marker -Value 'Synthetic user file, must survive update and uninstall' -Encoding ascii
    Run-Install 'upgrade'
    if (!(Test-Path $marker) -or !(Test-Path (Join-Path $backup 'QuickSnap.exe'))) { throw 'Upgrade did not preserve the user marker or previous executable backup' }
    $uninstaller = Join-Path $testDir 'unins000.exe'
    if (!(Test-Path $uninstaller)) { throw 'Uninstaller not found' }
    $p = Start-Process -FilePath $uninstaller -ArgumentList @('/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART') -Wait -PassThru
    if ($p.ExitCode -ne 0) { throw "Uninstall failed: $($p.ExitCode)" }
    # Inno uninstaller may schedule its own EXE deletion after it exits.
    if ((Test-Path (Join-Path $testDir 'QuickSnap.exe')) -or !(Test-Path $marker) -or !(Test-Path (Join-Path $backup 'QuickSnap.exe'))) {
        throw 'Uninstall removed user data/backup or left installed program'
    }
    Write-Host 'Isolated install, upgrade backup, payload hashes and safe uninstall passed.'
} finally {
    if (Test-Path $testDir) { Remove-Item $testDir -Recurse -Force }
    if (Test-Path $backup) { Remove-Item $backup -Recurse -Force }
}
