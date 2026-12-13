# Run in Windows PowerShell on the target PC as the installed user.
# Does not start the app, sign in, change the installation or open cases.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][version]$ExpectedVersion,
    [Parameter(Mandatory)][ValidatePattern('^[0-9a-fA-F]{40}$')][string]$SigningThumbprint
)
$ErrorActionPreference = 'Stop'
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
$files = foreach ($name in 'Timeline-Downloader.exe','Timeline.SignIn.exe') {
    $path = Join-Path $app.InstallLocation $name
    $signature = Get-AuthenticodeSignature -LiteralPath $path
    if ($signature.Status -ne 'Valid' -or !$signature.TimeStamperCertificate -or
        $signature.SignerCertificate.Thumbprint -ne $SigningThumbprint -or
        $signature.SignerCertificate.Subject -cne $app.Publisher) {
        throw "Check the approved signer, publisher, timestamp and trust chain for $name."
    }
    [pscustomobject]@{
        File = $name
        Version = $app.Version
        Status = $signature.Status
        SHA256 = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
    }
}
$files
