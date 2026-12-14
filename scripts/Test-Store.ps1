# Run after Build.ps1 -StoreRehearsal in a clean checkout. Never install,
# publish or leave behind the disposable package used to test the upload path.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
function Assert-StoreRejection([scriptblock]$Action, [string]$Expected) {
    try { & $Action } catch {
        if ($_.Exception.Message -like $Expected) { return }
        throw
    }
    throw "Expected rejection matching $Expected."
}
$root = Split-Path -Parent $PSScriptRoot
. "$PSScriptRoot/SignPath.ps1"
. "$PSScriptRoot/Enterprise.ps1"
. "$PSScriptRoot/Store.ps1"
$version = Get-StorePackageVersion
$example = Join-Path $root 'docs/store-identity.example.json'
$rehearsal = Join-Path $root 'release/store-rehearsal'
$report = Get-Content -Raw -LiteralPath (Join-Path $rehearsal 'verification.json') | ConvertFrom-Json
if ($report.Identity.Name -cne (Read-StoreIdentity -Rehearsal).Name -or $report.PackageVersion -cne $version -or
    $report.Payload.Count -ne 10 -or $report.SHA256 -cnotmatch '^[0-9a-f]{64}$' -or
    @(Get-ChildItem -LiteralPath $rehearsal -Filter '*.msix' -Recurse -Force).Count) {
    throw 'Run a clean Store rehearsal first. Only verification data should be retained.'
}
Assert-StoreRejection { & "$PSScriptRoot/Build.ps1" -StoreRehearsal -Enterprise } 'Store builds cannot*'
Assert-StoreRejection { & "$PSScriptRoot/Build.ps1" -StoreRehearsal -PublicClientId 'fixture' } 'Store builds cannot*'
Assert-StoreRejection { & "$PSScriptRoot/Build.ps1" -StoreRehearsal -StoreIdentity $example } 'Choose either*'
Assert-StoreRejection { Read-StoreIdentity $example } 'Supply the exact*'
Assert-StoreRejection { New-StorePackage -Identity (Read-StoreIdentity -Rehearsal) } 'A rehearsal package*'
$folder = [IO.Directory]::CreateTempSubdirectory('timeline-store-test-')
Push-Location -LiteralPath $folder.FullName
try {
    $v = Join-Path $folder.FullName 'version.txt'
    foreach ($bad in '0.5.0.0','1.0.0.1','1.2.3','1.65536.2.0','1.2.0001.0','1.a.0.0') {
        Set-Content -LiteralPath $v -Value $bad
        Assert-StoreRejection { Get-StorePackageVersion $v } 'Store version requires*'
    }
    $inputPath = Join-Path $folder.FullName 'identity.json'
    foreach ($bad in '{}','{"Name":"valid","Name":"duplicate"}','{"Token":"unwanted"}') {
        Set-Content -LiteralPath $inputPath -Value $bad
        Assert-StoreRejection { Read-StoreIdentity $inputPath } 'Expected*'
    }
    $sample = @{
        Name='1234.LocalFixture'
        Publisher='CN=12345678-1234-1234-1234-123456789abc'
        PublisherDisplayName='Research & Testing'
        DisplayName='Timeline Downloader'
    }
    foreach ($pair in @(@('Name','TimelineDownloader.Desktop'), @('Publisher','missing-prefix'),
                        @('DisplayName',''), @('PublisherDisplayName',' trailing '))) {
        $bad = $sample.Clone()
        $bad[$pair[0]] = $pair[1]
        $bad | ConvertTo-Json | Set-Content -LiteralPath $inputPath
        Assert-StoreRejection { Read-StoreIdentity $inputPath } '*Partner Center*'
    }
    $sample | ConvertTo-Json | Set-Content -LiteralPath $inputPath
    $identity = Read-StoreIdentity $inputPath
    $tools = Get-WindowsPackagingTools -PackOnly
    $desktop = Join-Path $root 'build/bin/Timeline-Downloader.exe'
    $broker = Join-Path $root 'internal/winlogin/payload/Timeline.SignIn.exe'
    New-StorePackage $tools $desktop $broker $identity $version
    $out = Join-Path $folder.FullName "release/store/$version"
    $file = "Timeline-Downloader-Store-x64-$version.msix"
    $package = Join-Path $out $file
    $sha = (Get-FileHash -LiteralPath $package).Hash.ToLowerInvariant()
    $result = Get-Content -Raw -LiteralPath (Join-Path $out 'verification.json') | ConvertFrom-Json
    if ($result.SHA256 -cne $sha -or $result.Identity.Name -cne $sample.Name -or
        (Get-Content -LiteralPath (Join-Path $out 'SHA256SUMS.txt')) -cne "$sha  $file") {
        throw 'Upload report or package checksum mismatch.'
    }
    $layout = Join-Path $folder.FullName 'inspection'
    & (Join-Path $tools 'MakeAppx.exe') unpack /p $package /d $layout
    Assert-StoreLayout $layout $identity $version -Unpacked
    Assert-StoreRejection { Assert-StoreLayout $layout $identity '0.0.0.0' -Unpacked } 'Store package identity*'
    $path = Join-Path $layout 'AppxManifest.xml'
    $xml = [xml](Get-Content -Raw -LiteralPath $path)
    $xml.Package.Capabilities.Capability.Name = 'other'
    $xml.Save($path)
    Assert-StoreRejection { Assert-StoreLayout $layout $identity $version -Unpacked } 'Unexpected Store application*'
    Set-Content -LiteralPath (Join-Path $layout 'extra.txt') -Value 'fixture'
    Assert-StoreRejection { Assert-StoreLayout $layout $identity $version -Unpacked } 'Unexpected or missing file*'
    Remove-Item -LiteralPath (Join-Path $layout 'Timeline.SignIn.exe')
    $check = Start-Process -FilePath (Join-Path $layout 'Timeline-Downloader.exe') -ArgumentList '--check-store-layout' -WindowStyle Hidden -Wait -PassThru
    if ($check.ExitCode -ne 1) { throw 'The Store app accepted an absent helper or failed to run.' }
    Write-Output 'Store identity, version, channel separation, manifest, companion and upload checksum checks passed.'
} finally {
    Pop-Location
    $resolved = (Resolve-Path -LiteralPath $folder.FullName).Path
    if ($resolved -eq $folder.FullName -and (Split-Path -Leaf $resolved) -like 'timeline-store-test-*' -and
        (Split-Path -Parent $resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath())) {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
