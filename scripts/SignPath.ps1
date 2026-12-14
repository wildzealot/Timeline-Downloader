# Shared by the staged GitHub build and final verification on a separate runner.
function Get-TimelineProductVersion {
    $info = (Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot '../wails.json') | ConvertFrom-Json).info
    if ($info.productName -cne 'Timeline Downloader' -or $info.productVersion -notmatch '^[0-9]+\.[0-9]+\.[0-9]+$') {
        throw 'Expected Timeline Downloader with a numeric product version.'
    }
    return $info.productVersion + '.0'
}

function Assert-TimelineMetadata {
    param([string]$Path, [ValidateSet('helper','desktop')][string]$Component)
    $expected = if ($Component -eq 'helper') { 'Timeline.SignIn.exe' } else { 'Timeline-Downloader.exe' }
    $item = Get-Item -LiteralPath $Path -ErrorAction Stop
    $version = Get-TimelineProductVersion
    $info = $item.VersionInfo
    if ($item.Name -cne $expected -or $info.ProductName -cne 'Timeline Downloader' -or
        $info.CompanyName -cne 'wildzealot' -or $info.ProductVersion -cne $version -or $info.FileVersion -cne $version) {
        throw "Check the filename, product, company and version of $expected. Expected $version."
    }
}

# Compare the Windows Authenticode digest of both files. The ordinary SHA-256
# changes when signing. We use that ordinary hash later for distribution.
if (-not ('TimelineRelease' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.IO;
using System.ComponentModel;
using System.Runtime.InteropServices;
using Microsoft.Win32.SafeHandles;
public static class TimelineRelease {
    [DllImport("wintrust.dll", CharSet = CharSet.Unicode, ExactSpelling = true, SetLastError = true)]
    static extern bool CryptCATAdminAcquireContext2(out IntPtr context, IntPtr subsystem, string algorithm, IntPtr policy, uint flags);
    [DllImport("wintrust.dll", ExactSpelling = true, SetLastError = true)]
    static extern bool CryptCATAdminCalcHashFromFileHandle2(IntPtr context, SafeFileHandle handle, ref uint size, [Out] byte[] hash, uint flags);
    [DllImport("wintrust.dll", ExactSpelling = true)]
    static extern bool CryptCATAdminReleaseContext(IntPtr context, uint flags);

    public static string Digest(string path) {
        if (!CryptCATAdminAcquireContext2(out IntPtr context, IntPtr.Zero, "SHA256", IntPtr.Zero, 0))
            throw new Win32Exception(Marshal.GetLastWin32Error());
        try {
            using (var input = File.OpenRead(path)) {
                uint size = 32;
                byte[] hash = new byte[size];
                if (!CryptCATAdminCalcHashFromFileHandle2(context, input.SafeFileHandle, ref size, hash, 0))
                    throw new Win32Exception(Marshal.GetLastWin32Error());
                if (size != 32) throw new InvalidDataException("Unexpected Windows digest length.");
                return Convert.ToHexString(hash);
            }
        } finally { CryptCATAdminReleaseContext(context, 0); }
    }

    public static void VerifyEmbedded(string desktop, string helper) {
        var binary = File.ReadAllBytes(desktop);
        var payload = File.ReadAllBytes(helper);
        if (payload.Length == 0 || binary.AsSpan().IndexOf(payload) < 0)
            throw new InvalidDataException("The verified sign-in component is missing from the desktop app.");
    }
}
'@
}

function Assert-TimelinePayload {
    param([string]$Original, [string]$Returned)
    if ([TimelineRelease]::Digest((Get-Item -LiteralPath $Original).FullName) -cne
        [TimelineRelease]::Digest((Get-Item -LiteralPath $Returned).FullName)) {
        throw 'The Windows digest of the returned program differs from this workflow build.'
    }
}

function Assert-FoundationBinary {
    param([string]$Original, [string]$Returned, [ValidateSet('helper','desktop')][string]$Component)
    Assert-TimelineMetadata $Original $Component
    Assert-TimelineMetadata $Returned $Component
    $signature = Get-AuthenticodeSignature -LiteralPath $Returned
    if ($signature.Status -ne 'Valid' -or $signature.SignatureType -ne 'Authenticode' -or
        !$signature.SignerCertificate -or !$signature.TimeStamperCertificate) {
        throw "A valid timestamped Authenticode signature is required for $Component."
    }
    $publisher = $signature.SignerCertificate.GetNameInfo([Security.Cryptography.X509Certificates.X509NameType]::SimpleName, $false)
    if ($publisher -cne 'SignPath Foundation') { throw "Unexpected publisher for $Component." }
    . "$PSScriptRoot/Enterprise.ps1"
    $signTool = Join-Path (Get-WindowsPackagingTools) 'SignTool.exe'
    & $signTool verify /pa /all /tw $Returned | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "Windows signature or timestamp verification failed for $Component." }
    Assert-TimelinePayload $Original $Returned
    Write-Host "Verified $Component, publisher, timestamp and match to this build."
}
