$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'Version-Check.ps1')
$expected = '1.2.3'
# Actual Inno Setup ProductVersion contains a long tail of padding, and
# Windows VersionInfo may also expose NUL or the numeric fourth field.
$valid = @(
    '1.2.3',
    '1.2.3.0',
    ('1.2.3' + (' ' * 45)),
    ('1.2.3.0' + [char]0 + '   ' + [char]0),
    ('' + [char]0 + ' 1.2.3 ' + [char]0)
)
foreach ($value in $valid) {
    if ((Get-NormalizedReleaseVersion $value) -cne $expected) {
        throw 'Expected padded release version was rejected'
    }
    Assert-ExactReleaseVersion -Actual $value -Expected $expected -Label 'Positive version fixture'
}
$invalid = @('1.2.4','1.2.30','1.2.3.1','01.2.3','1.2.03','1.2.3-preview','1.2. 3',('1.2.3' + [char]0 + '4'),'',$null)
foreach ($value in $invalid) {
    $rejected = $false
    try { Assert-ExactReleaseVersion -Actual $value -Expected $expected -Label 'Negative version fixture' }
    catch { $rejected = $true }
    if (!$rejected) { throw 'Incorrect or malformed version was accepted' }
}
Write-Host 'Padded ProductVersion and strict exact version regression tests passed.'
