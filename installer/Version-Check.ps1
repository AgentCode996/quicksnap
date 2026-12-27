# PE StringFileInfo values may be fixed-width fields padded with spaces
# and NULs. Strip only boundary padding. Do not accept an arbitrary prefix,
# suffix, any internal whitespace/NUL, or a nonzero fourth version component.
function Get-NormalizedReleaseVersion {
    param([AllowNull()][AllowEmptyString()][string]$Value)
    if ([string]::IsNullOrEmpty($Value)) { return $null }
    $clean = [regex]::Replace($Value, '^[\s\x00]+|[\s\x00]+$', '')
    if ($clean -notmatch '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.0)?$') { return $null }
    $parts = $clean.Split('.')
    return ($parts[0..2] -join '.')
}
function Assert-ExactReleaseVersion {
    param(
        [AllowNull()][AllowEmptyString()][string]$Actual,
        [Parameter(Mandatory=$true)][string]$Expected,
        [Parameter(Mandatory=$true)][string]$Label
    )
    $actualVersion = Get-NormalizedReleaseVersion $Actual
    $expectedVersion = Get-NormalizedReleaseVersion $Expected
    if (!$actualVersion -or !$expectedVersion -or $actualVersion -cne $expectedVersion) {
        throw "$Label version mismatch: normalized '$actualVersion', expected '$expectedVersion'"
    }
    Write-Host "$Label version verified: $actualVersion"
}
