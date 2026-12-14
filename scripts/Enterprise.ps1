# The Store and enterprise MSIX builds share the SDK and package layout.
function Get-WindowsPackagingTools {
    param([switch]$PackOnly)
    $bin = Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'Windows Kits\10\bin'
    $sdk = Get-ChildItem -LiteralPath $bin -Directory | Where-Object {
        $_.Name -match '^10\.0\.[0-9]+\.0$' -and [version]$_.Name -ge [version]'10.0.19041.0' -and
        (Test-Path -LiteralPath (Join-Path $_.FullName 'x64\MakeAppx.exe')) -and
        ($PackOnly -or (Test-Path -LiteralPath (Join-Path $_.FullName 'x64\SignTool.exe')))
    } | Sort-Object -Property { [version]$_.Name } -Descending | Select-Object -First 1
    if (!$sdk) { throw 'Install Windows SDK 10.0.19041 or later with x64 MakeAppx. Enterprise builds also need SignTool.' }
    return Join-Path $sdk.FullName 'x64'
}

function Set-EnterpriseSignature {
    param([string]$Tools, [string]$Path, [string]$Thumbprint, [uri]$Server)
    $sign = Join-Path $Tools 'SignTool.exe'
    & $sign sign /sha1 $Thumbprint /fd SHA256 /tr $Server.AbsoluteUri /td SHA256 $Path
    if ($LASTEXITCODE -ne 0) { throw 'Signing or timestamping failed.' }
    # /tw reports a missing timestamp as a warning. Treat any warning as failure.
    & $sign verify /pa /all /tw $Path
    if ($LASTEXITCODE -ne 0) { throw 'Verification failed. No enterprise package will be released.' }
}

function New-WindowsPackageLayout {
    param([string]$Stage, [string]$Executable, [string]$Broker, [string]$Publisher, [string]$DisplayName, [string]$Version,
          [string]$PackageName='TimelineDownloader.Desktop', [string]$ProductName='Timeline Downloader')
    $root = Split-Path -Parent $PSScriptRoot
    $null = New-Item -ItemType Directory -Path $Stage -ErrorAction Stop
    $assets = New-Item -ItemType Directory -Path (Join-Path $Stage 'Assets')
    Copy-Item -LiteralPath $Executable -Destination (Join-Path $Stage 'Timeline-Downloader.exe')
    Copy-Item -LiteralPath $Broker -Destination (Join-Path $Stage 'Timeline.SignIn.exe')
    foreach ($item in @('LICENSE','frontend/src/notices.txt','docs/QUICKSTART.txt')) {
        Copy-Item -LiteralPath (Join-Path $root $item) -Destination $Stage
    }
    Add-Type -AssemblyName System.Drawing
    $icon = [Drawing.Image]::FromFile((Join-Path $root 'build/appicon.png'))
    try {
        foreach ($size in 44,50,150) {
            $bitmap = [Drawing.Bitmap]::new($icon, $size, $size)
            try {
                $bitmap.Save((Join-Path $assets.FullName "Logo$size.png"), [Drawing.Imaging.ImageFormat]::Png)
            } finally { $bitmap.Dispose() }
        }
    } finally { $icon.Dispose() }
    $publisherName = [Security.SecurityElement]::Escape($Publisher)
    $label = [Security.SecurityElement]::Escape($DisplayName)
    $identity = [Security.SecurityElement]::Escape($PackageName)
    $title = [Security.SecurityElement]::Escape($ProductName)
    $xml = @"
<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
         xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
         xmlns:uap10="http://schemas.microsoft.com/appx/manifest/uap/windows10/10"
         xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
         IgnorableNamespaces="uap uap10 rescap">
  <Identity Name="$identity" Version="$Version" Publisher="$publisherName" ProcessorArchitecture="x64" />
  <Properties>
    <DisplayName>$title</DisplayName>
    <PublisherDisplayName>$label</PublisherDisplayName>
    <Logo>Assets\Logo50.png</Logo>
  </Properties>
  <Resources><Resource Language="en-US" /></Resources>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.19041.0" MaxVersionTested="10.0.26100.0" />
  </Dependencies>
  <Capabilities><rescap:Capability Name="runFullTrust" /></Capabilities>
  <Applications>
    <Application Id="TimelineDownloader" Executable="Timeline-Downloader.exe"
                 uap10:RuntimeBehavior="packagedClassicApp" uap10:TrustLevel="mediumIL">
      <uap:VisualElements DisplayName="$title" Description="Investigate Microsoft Defender activity"
         Square150x150Logo="Assets\Logo150.png" Square44x44Logo="Assets\Logo44.png" BackgroundColor="#131E36" />
    </Application>
  </Applications>
</Package>
"@
    Set-Content -LiteralPath (Join-Path $Stage 'AppxManifest.xml') -Value $xml -Encoding utf8NoBOM
}

# Validate the files that Windows will unpack, including the signed binaries.
function Assert-EnterprisePayload {
    param([string]$Stage, [string]$Extracted)
    foreach ($item in Get-ChildItem -LiteralPath $Stage -File -Recurse) {
        $relative = [IO.Path]::GetRelativePath($Stage, $item.FullName)
        $dest = Join-Path $Extracted $relative
        if (!(Test-Path -LiteralPath $dest -PathType Leaf) -or
            (Get-FileHash -LiteralPath $item.FullName).Hash -ne (Get-FileHash -LiteralPath $dest).Hash) {
            throw "Package content mismatch for $relative."
        }
    }
}

function Assert-EnterpriseUpgrade {
    param([string]$Previous, [string]$Next)
    $before = ([xml](Get-Content -Raw -LiteralPath $Previous)).Package
    $after = ([xml](Get-Content -Raw -LiteralPath $Next)).Package
    foreach ($key in 'Name','Publisher','ProcessorArchitecture','ResourceId') {
        if ($before.Identity.$key -cne $after.Identity.$key) {
            throw "Package identity changed at $key."
        }
    }
    foreach ($key in 'Id','Executable') {
        if ($before.Applications.Application.$key -cne $after.Applications.Application.$key) {
            throw "Application identity changed at $key."
        }
    }
    if ([version]$after.Identity.Version -le [version]$before.Identity.Version) {
        throw 'An in-place upgrade requires a higher version.'
    }
}

function New-EnterpriseInstaller {
    param([string]$Tools,[string]$Executable,[string]$Broker,[Security.Cryptography.X509Certificates.X509Certificate2]$Certificate,[uri]$Server)
    $version = (Get-Content -Raw -LiteralPath 'wails.json' | ConvertFrom-Json).info.productVersion + '.0'
    $folder = [IO.Directory]::CreateTempSubdirectory('timeline-msix-')
    $stage = Join-Path $folder.FullName 'layout'
    $file = "Timeline-Downloader-x64-$version.msix"
    $package = Join-Path $folder.FullName $file
    try {
        $label = $Certificate.GetNameInfo([Security.Cryptography.X509Certificates.X509NameType]::SimpleName,$false)
        New-WindowsPackageLayout $stage $Executable $Broker $Certificate.Subject $label $version
        & (Join-Path $Tools 'MakeAppx.exe') pack /d $stage /p $package /h SHA256
        if ($LASTEXITCODE -ne 0) { throw 'Windows SDK package validation failed.' }
        Set-EnterpriseSignature $Tools $package $Certificate.Thumbprint $Server
        $extracted = Join-Path $folder.FullName 'verified'
        & (Join-Path $Tools 'MakeAppx.exe') unpack /p $package /d $extracted
        if ($LASTEXITCODE -ne 0) { throw 'The signed package could not be reopened.' }
        Assert-EnterprisePayload $stage $extracted
        $out = New-Item -ItemType Directory -Path "release/enterprise/$version" -Force
        $target = Join-Path $out.FullName $file
        Copy-Item -LiteralPath $package -Destination $target -Force
        $hash = (Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $file" | Set-Content -LiteralPath (Join-Path $out.FullName 'SHA256SUMS.txt') -Encoding ascii
        Write-Output "Signed organization package saved to $target"
    } finally {
        $resolved = (Resolve-Path -LiteralPath $folder.FullName).Path
        if ($resolved -eq $folder.FullName -and (Split-Path -Leaf $resolved) -like 'timeline-msix-*' -and
            (Split-Path -Parent $resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath())) {
            Remove-Item -LiteralPath $resolved -Recurse -Force
        }
    }
}
