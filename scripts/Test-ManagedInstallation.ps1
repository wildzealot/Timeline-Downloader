# Run in Windows PowerShell on the target PC as the installed user.
# Does not start the app, sign in, change the installation or open cases.
[CmdletBinding(DefaultParameterSetName='Inspect')]
param(
    [Parameter(Mandatory)][version]$ExpectedVersion,
    [Parameter(Mandatory)][ValidatePattern('^[0-9a-fA-F]{40}$')][string]$SigningThumbprint,
    [Parameter(Mandatory,ParameterSetName='Compare')][ValidateNotNullOrEmpty()][string]$ApprovedPackage,
    [Parameter(Mandatory,ParameterSetName='Compare')][ValidatePattern('^[0-9a-fA-F]{64}$')][string]$PackageSHA256
)
$ErrorActionPreference = 'Stop'
$names = 'Timeline-Downloader.exe','Timeline.SignIn.exe'

function Get-ApprovedPayloadHashes {
    # Keep one read handle from the package hash through both entry hashes.
    # Use only the exact MSIX already approved by the deployment team.
    Add-Type -AssemblyName System.IO.Compression
    $file = Get-Item -LiteralPath $ApprovedPackage
    if ($file -isnot [IO.FileInfo] -or $file.Extension -ne '.msix') {
        throw 'Select the approved MSIX file.'
    }
    $stream = $file.OpenRead()
    try {
        if ((Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne $PackageSHA256) {
            throw 'The MSIX does not match the SHA-256 digest in the approved build record.'
        }
        $stream.Position = 0
        $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Read, $true)
        try {
            $hashes = @{}
            foreach ($name in $names) {
                $entries = @($archive.Entries | Where-Object { $_.FullName -eq $name })
                if ($entries.Count -ne 1 -or $entries[0].Length -le 0) {
                    throw "Expected exactly one copy of $name at the root of the approved MSIX."
                }
                $entry = $entries[0].Open()
                try {
                    $hashes[$name] = (Get-FileHash -InputStream $entry -Algorithm SHA256).Hash
                } finally { $entry.Dispose() }
            }
            return $hashes
        } finally { $archive.Dispose() }
    } finally { $stream.Dispose() }
}

$packages = @(Get-AppxPackage -Name 'TimelineDownloader.Desktop')
if ($packages.Count -ne 1) {
    throw 'Expected one installed Timeline Downloader MSIX for this Windows profile.'
}
$app = $packages[0]
if ([version]$app.Version -ne $ExpectedVersion -or
    [string]$app.Architecture -ne 'X64' -or [string]$app.Status -ne 'Ok') {
    throw 'The installed package version, architecture or Windows status needs review.'
}
if (!$app.InstallLocation -or !$app.Publisher) { throw 'Missing Windows package identity or installation path.' }
$expected = $null
if ($PSCmdlet.ParameterSetName -eq 'Compare') { $expected = Get-ApprovedPayloadHashes }
$files = foreach ($name in $names) {
    $path = Join-Path $app.InstallLocation $name
    $signature = Get-AuthenticodeSignature -LiteralPath $path
    if ($signature.Status -ne 'Valid' -or !$signature.TimeStamperCertificate -or
        $signature.SignerCertificate.Thumbprint -ne $SigningThumbprint -or
        $signature.SignerCertificate.Subject -cne $app.Publisher) {
        throw "Check the approved signer, publisher, timestamp and trust chain for $name."
    }
    $actual = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
    if ($expected -and $expected[$name] -ne $actual) {
        throw "Installed file $name differs from the approved MSIX. Pause deployment and verify the installation."
    }
    [pscustomobject]@{
        File = $name
        Version = $app.Version
        Status = $signature.Status
        SHA256 = $actual
        PackageComparison = if ($expected) { 'Matched' } else { 'Not checked' }
    }
}
$files
