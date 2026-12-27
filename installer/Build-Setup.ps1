param([Parameter(Mandatory=$true)][ValidatePattern('^\d+\.\d+\.\d+$')][string]$Version)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'Version-Check.ps1')
# Official 6.7.4 setup script installs ISCC.exe into {app}, and languages into {app}\Languages.
# https://raw.githubusercontent.com/jrsoftware/issrc/is-6_7_4/setup.iss
# Official /PORTABLE=1 mode disables saved installation path reuse:
# https://raw.githubusercontent.com/jrsoftware/issrc/is-6_7_4/isportable.iss
# https://jrsoftware.org/inno-setup/downloads/verify
$toolVersion = '6.7.4'
$toolRoot = Join-Path $env:RUNNER_TEMP ("QuickSnap-InnoSetup-$toolVersion-" + [Guid]::NewGuid().ToString('N'))
$toolInstaller = Join-Path $env:RUNNER_TEMP "innosetup-$toolVersion.exe"
$toolLog = Join-Path $env:RUNNER_TEMP ('QuickSnap-inno-compiler-install-' + [Guid]::NewGuid().ToString('N') + '.log')
$url = 'https://github.com/jrsoftware/issrc/releases/download/is-6_7_4/innosetup-6.7.4.exe'
Invoke-WebRequest -Uri $url -OutFile $toolInstaller
$sig = Get-AuthenticodeSignature -FilePath $toolInstaller
if ($sig.Status -ne 'Valid' -or !$sig.SignerCertificate -or $sig.SignerCertificate.Subject -notmatch '(?i)(?:^|,\s*)CN=Pyrsys B\.V\.(?:,|$)') {
    throw 'Official Inno Setup installer Authenticode publisher validation failed.'
}
Write-Host "Inno Setup publisher verified: $($sig.SignerCertificate.Subject)"
$installerInfo=(Get-Item $toolInstaller).VersionInfo
Write-Host ("Signed official installer metadata: FileVersion={0}; ProductVersion={1}" -f $installerInfo.FileVersion,$installerInfo.ProductVersion)
# Official portable mode ignores saved paths; English compiler-install logging
# is predictable while the product installer remains Simplified Chinese.
$installArgs = @('/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART','/SP-','/CURRENTUSER','/PORTABLE=1','/NOICONS','/LANG=english',('/DIR="{0}"' -f $toolRoot),('/LOG="{0}"' -f $toolLog))
$p = Start-Process -FilePath $toolInstaller -ArgumentList $installArgs -Wait -PassThru
if ($p.ExitCode -ne 0) { throw "Inno Setup compiler portable install failed: $($p.ExitCode)" }

# Search only the unique requested folder or exact compiler destination in
# this signed install's log, never an arbitrary compiler somewhere on disk.
$candidates = [System.Collections.Generic.List[string]]::new()
[void]$candidates.Add((Join-Path $toolRoot 'ISCC.exe'))
for ($attempt = 0; $attempt -lt 12; $attempt++) {
    if (Test-Path $toolRoot -PathType Container) {
        Get-ChildItem -Path $toolRoot -Filter ISCC.exe -File -Recurse -ErrorAction SilentlyContinue |
            ForEach-Object { if (!$candidates.Contains($_.FullName)) { [void]$candidates.Add($_.FullName) } }
    }
    if (Test-Path $toolLog) {
        Get-Content $toolLog | ForEach-Object {
            if ($_ -match '(?i)Dest filename:\s*(.+[\\/]ISCC\.exe)\s*$') {
                $dest = $Matches[1].Trim('"')
                if (!$candidates.Contains($dest)) { [void]$candidates.Add($dest) }
            }
        }
    }
    if (@($candidates | Where-Object { Test-Path $_ -PathType Leaf }).Count -gt 0) { break }
    Start-Sleep -Seconds 2
}
$iscc = $null
$index = 0
foreach ($candidate in $candidates) {
    $index++
    $exists = Test-Path $candidate -PathType Leaf
    Write-Host ("Compiler candidate #{0}: ISCC.exe exists={1}" -f $index,$exists)
    if (!$exists) { continue }
    $info = (Get-Item $candidate).VersionInfo
    Write-Host ("Compiler candidate #{0}: FileVersion='{1}', ProductVersion='{2}', file parts={3}.{4}.{5}.{6}, product parts={7}.{8}.{9}.{10}" -f $index,$info.FileVersion,$info.ProductVersion,$info.FileMajorPart,$info.FileMinorPart,$info.FileBuildPart,$info.FilePrivatePart,$info.ProductMajorPart,$info.ProductMinorPart,$info.ProductBuildPart,$info.ProductPrivatePart)
    # ISCC is the front-end. Its PE version fields need not identify the
    # exact compiler DLL release. The fixed, Authenticode-verified official
    # installer is the trust anchor; require the actual engine version below.
    $candidateRoot = Split-Path -Parent $candidate
    if (!(Test-Path (Join-Path $candidateRoot 'ISCmplr.dll') -PathType Leaf)) {
        Write-Host ("Compiler candidate #{0}: official compiler engine missing" -f $index)
        continue
    }
    # The unique portable directory is populated only by the verified package.
    # If the signed install's log reported any other directory, also require
    # the front-end itself to carry the same valid official publisher signature.
    $uniquePrefix = [IO.Path]::GetFullPath($toolRoot).TrimEnd([char]92) + [char]92
    if (![IO.Path]::GetFullPath($candidate).StartsWith($uniquePrefix,[StringComparison]::OrdinalIgnoreCase)) {
        $candidateSig = Get-AuthenticodeSignature -FilePath $candidate
        if ($candidateSig.Status -ne 'Valid' -or !$candidateSig.SignerCertificate -or $candidateSig.SignerCertificate.Subject -notmatch '(?i)(?:^|,\s*)CN=Pyrsys B\.V\.(?:,|$)') {
            Write-Host ("Compiler candidate #{0}: unexpected location without official signature" -f $index)
            continue
        }
    }
    $iscc = $candidate
    break
}
if (!$iscc) {
    Write-Host "Requested portable location exists=$(Test-Path $toolRoot); install log available=$(Test-Path $toolLog)"
    if (Test-Path $toolLog) {
        Get-Content $toolLog | ForEach-Object {
            if ($_ -match '(?i)(installation process succeeded|installation process failed|setup exit code|error code|installation was canceled)') {Write-Host "Installer diagnostic: $($Matches[1])"}
        }
    }
    throw 'Verified Inno Setup installation did not yield ISCC.exe and its compiler engine.'
}
$compilerRoot = Split-Path -Parent $iscc
$languageDir = Join-Path $compilerRoot 'Languages'
$expectedZh = Join-Path $languageDir 'ChineseSimplified.isl'
$defaultMessages = Join-Path $compilerRoot 'Default.isl'
if (!(Test-Path $defaultMessages -PathType Leaf)) { throw 'Verified compiler default language resource missing' }
New-Item -ItemType Directory -Force -Path $languageDir | Out-Null

# Inno Setup 6.7.4 does NOT ship Simplified Chinese in its installed language
# directory. The source repository carries it as an unofficial translation.
# Pin the actual upstream bytes vendored from the official immutable source:
# https://raw.githubusercontent.com/jrsoftware/issrc/c2913c993858a781fcb455bac8b8949c1c366cb8/Files/Languages/Unofficial/ChineseSimplified.isl
# The vendored source file was independently downloaded and SHA256 checked.
# No external network download or executable is needed for localization.
$vendorZh = Join-Path $PSScriptRoot 'languages/ChineseSimplified.isl'
$fallbackZh = Join-Path $PSScriptRoot 'languages/QuickSnapChineseFallback.isl'
$expectedHash = '7d544b9bb1d142cfa11f2e5d3cc8abe2e55f8e066c5124e3772675aa236e1278'
$useVendor = (Test-Path $vendorZh -PathType Leaf)
if ($useVendor) {
    $actualHash = (Get-FileHash $vendorZh -Algorithm SHA256).Hash.ToLowerInvariant()
    $raw = Get-Content -LiteralPath $vendorZh -Raw -Encoding utf8
    $useVendor = ($actualHash -eq $expectedHash -and $raw -match '(?im)^\s*LanguageID\s*=\s*\$0804\s*$')
}
if ($useVendor) {
    Copy-Item -LiteralPath $vendorZh -Destination $expectedZh -Force
    Write-Host "Verified upstream Simplified Chinese translation: SHA256 $expectedHash"
} else {
    # Fallback never consumes an unverified community file. Signed Default.isl
    # remains the baseline; our own short Chinese overrides are merged on top.
    Write-Warning 'Verified upstream Chinese file unavailable; using signed Default.isl and original QuickSnap Chinese wizard labels.'
    if (!(Test-Path $fallbackZh -PathType Leaf)) { throw 'Local Chinese fallback resource missing' }
    $raw = Get-Content -LiteralPath $fallbackZh -Raw -Encoding utf8
    if ($raw -notmatch '(?im)^\s*LanguageID\s*=\s*\$0804\s*$') { throw 'Local Chinese fallback metadata invalid' }
    Copy-Item -LiteralPath $fallbackZh -Destination $expectedZh -Force
}
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root 'dist'
New-Item -ItemType Directory -Path $dist -Force | Out-Null
# The official pinned 6.7.4 source documents the actual version banner:
# ISCC.dpr obtains Ver := ISDllGetVersion and prints Ver.Title + Ver.Version
# during a non-quiet compile. Compiler.Compile.pas gets these from the
# Shared.Struct.pas constants SetupTitle='Inno Setup', SetupVersion='6.7.4'.
# https://raw.githubusercontent.com/jrsoftware/issrc/is-6_7_4/Projects/ISCC.dpr
# https://raw.githubusercontent.com/jrsoftware/issrc/is-6_7_4/Projects/Src/Compiler.Compile.pas
# https://raw.githubusercontent.com/jrsoftware/issrc/is-6_7_4/Projects/Src/Shared.Struct.pas
# /? only prints a generic Inno Setup 6 banner, so it cannot pin the patch.
# Compile non-quiet, capture stdout, and require the actual engine's version
# before any installer can be published. Do not trust a PE text-field guess.
$buildOutput = @(& $iscc "/DMyAppVersion=$Version" "/O$dist" (Join-Path $PSScriptRoot 'QuickSnap.iss') 2>&1 | ForEach-Object { $_.ToString() })
$compileExit = $LASTEXITCODE
$banner = @($buildOutput | Where-Object { $_ -match '^Inno Setup 6 Command-Line Compiler' })
$engine = @($buildOutput | Where-Object { $_ -match '^Compiler engine version:' })
foreach ($line in ($banner + $engine)) { Write-Host $line }
if ($compileExit -ne 0) {
    $buildOutput | Where-Object { $_ -notmatch '^Licensee name:' } | Select-Object -Last 40 | ForEach-Object { Write-Host $_ }
    throw "QuickSnap installer compilation failed: $compileExit"
}
if ($engine.Count -ne 1 -or $engine[0] -notmatch '^Compiler engine version:\s+Inno Setup\s+6\.7\.4\s*$') {
    throw 'Actual compiler engine did not confirm the pinned official 6.7.4 version.'
}
Write-Host 'Pinned actual Inno Setup 6.7.4 engine verified.'
$setup = Join-Path $dist "QuickSnap-v$Version-Windows-x64-Setup.exe"
if (!(Test-Path $setup) -or (Get-Item $setup).Length -lt 1MB) { throw 'Installer output missing or incomplete.' }
$actual = (Get-Item $setup).VersionInfo.ProductVersion
Assert-ExactReleaseVersion -Actual $actual -Expected $Version -Label "Installer PE resource"
Write-Host "Installer compiled: $([IO.Path]::GetFileName($setup))"
