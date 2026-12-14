# Public Store uploads use the Partner Center identity. No private certificate,
# tenant settings, Store credentials or publishing APIs belong in this build.
function Get-StorePackageVersion {
    param([string]$Path=(Join-Path $PSScriptRoot '../build/windows/store-version.txt'))
    $value = (Get-Content -LiteralPath $Path -Raw -ErrorAction Stop).Trim()
    if ($value -cnotmatch '^[1-9][0-9]{0,4}\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.0$' -or
        @($value.Split('.') | Where-Object { [int]$_ -gt 65535 }).Count) {
        throw 'Store version requires Major.Minor.Build.0, with a positive major and components through 65535.'
    }
    return $value
}

function Read-StoreIdentity {
    param([string]$Path, [switch]$Rehearsal)
    if ($Rehearsal) {
        if ($Path) { throw 'The rehearsal cannot take a real product identity.' }
        return [ordered]@{
            Name = 'Local.TimelineDownloader.Rehearsal'
            Publisher = 'CN=Local MSIX Rehearsal'
            PublisherDisplayName = 'Sample & Validation'
            DisplayName = 'Timeline Downloader'
        }
    }
    $fields = @('Name','Publisher','PublisherDisplayName','DisplayName')
    # Check for duplicates before PowerShell's JSON converter can collapse keys.
    $json = [System.Text.Json.JsonDocument]::Parse([string](Get-Content -LiteralPath $Path -Raw -ErrorAction Stop))
    try {
        $identity = [ordered]@{}
        foreach ($item in $json.RootElement.EnumerateObject()) {
            if ($item.Name -cnotin $fields -or $identity.Contains($item.Name)) {
                throw 'Expected only the four distinct Partner Center fields.'
            }
            $value = $item.Value.GetString()
            if ([string]::IsNullOrWhiteSpace($value) -or $value.Trim() -cne $value -or $value -match '[\x00-\x1f]' -or
                $value -match '^(CN=)?(REPLACE[_ ]|PASTE[_ ]|YOUR[._ ]|<)' -or $value -match 'Local\.TimelineDownloader\.Rehearsal|Local MSIX Rehearsal') {
                throw "Supply the exact Partner Center value for $($item.Name)."
            }
            $identity[$item.Name] = $value
        }
        if ($identity.Count -ne 4) { throw 'Expected all four Partner Center fields.' }
        if ($identity.Name -cnotmatch '^[A-Za-z0-9.-]{3,50}$' -or $identity.Name -eq 'TimelineDownloader.Desktop') {
            throw 'Use the assigned Package/Identity/Name from Partner Center.'
        }
        if ($identity.Publisher -cnotmatch '^CN=.+$' -or $identity.Publisher.Length -gt 8192) {
            throw 'Use Package/Identity/Publisher from Partner Center, including the CN= prefix.'
        }
        foreach ($key in 'DisplayName','PublisherDisplayName') {
            if ($identity[$key].Length -gt 256 -or $identity[$key] -match '^ms-resource:') {
                throw "Use the literal $key value shown in Partner Center."
            }
        }
        return $identity
    } finally { $json.Dispose() }
}

function Assert-StoreLayout {
    param([string]$Layout, $Identity, [string]$Version, [switch]$Unpacked)
    $expected = @('AppxManifest.xml','Timeline-Downloader.exe','Timeline.SignIn.exe','LICENSE','notices.txt','QUICKSTART.txt',
                  'Assets/Logo44.png','Assets/Logo50.png','Assets/Logo150.png')
    # MakeAppx generates the block map at pack time. It must never be staged.
    if ($Unpacked) { $expected += 'AppxBlockMap.xml' }
    $files = @(Get-ChildItem -LiteralPath $Layout -File -Recurse -Force | ForEach-Object {
        [IO.Path]::GetRelativePath($Layout,$_.FullName).Replace('\','/')
    })
    $changes = Compare-Object -ReferenceObject $expected -DifferenceObject $files -CaseSensitive
    if ($changes) {
        throw "Unexpected or missing file in the Store payload. Check $($changes.InputObject -join ', ')."
    }
    $manifest = ([xml](Get-Content -LiteralPath (Join-Path $Layout 'AppxManifest.xml') -Raw)).Package
    $app = $manifest.Applications.Application
    if ($manifest.Identity.Name -cne $Identity.Name -or $manifest.Identity.Publisher -cne $Identity.Publisher -or
        $manifest.Properties.PublisherDisplayName -cne $Identity.PublisherDisplayName -or
        $manifest.Properties.DisplayName -cne $Identity.DisplayName -or $app.VisualElements.DisplayName -cne $Identity.DisplayName -or
        $manifest.Identity.Version -cne $Version -or $manifest.Identity.ProcessorArchitecture -cne 'x64') {
        throw 'Store package identity or version mismatch.'
    }
    if ($manifest.Applications.ChildNodes.Count -ne 1 -or $app.Id -cne 'TimelineDownloader' -or
        $app.Executable -cne 'Timeline-Downloader.exe' -or $app.RuntimeBehavior -cne 'packagedClassicApp' -or
        $app.TrustLevel -cne 'mediumIL' -or $manifest.Capabilities.ChildNodes.Count -ne 1 -or
        $manifest.Capabilities.Capability.Name -cne 'runFullTrust' -or $manifest.SelectNodes("//*[local-name()='Extension']").Count) {
        throw 'Unexpected Store application entry point or capability.'
    }
    $desktop = Join-Path $Layout 'Timeline-Downloader.exe'
    $helper = Join-Path $Layout 'Timeline.SignIn.exe'
    Assert-TimelineMetadata $desktop desktop
    Assert-TimelineMetadata $helper helper
    [TimelineRelease]::VerifyEmbedded($desktop, $helper)
}

function New-StorePackage {
    param([string]$Tools, [string]$Executable, [string]$Broker, $Identity, [string]$Version, [switch]$Rehearsal, [string]$PublisherClientId)
    if (!$Rehearsal -and ($Identity.Name -eq 'Local.TimelineDownloader.Rehearsal' -or $Identity.Publisher -eq 'CN=Local MSIX Rehearsal')) {
        throw 'A rehearsal package cannot be published.'
    }
    $temp = [IO.Directory]::CreateTempSubdirectory('timeline-store-')
    try {
        $pack = Join-Path $Tools 'MakeAppx.exe'
        $stage = Join-Path $temp.FullName 'layout'
        $unpacked = Join-Path $temp.FullName 'verified'
        $file = "Timeline-Downloader-Store-x64-$Version.msix"
        $package = Join-Path $temp.FullName $file
        New-WindowsPackageLayout -Stage $stage -Executable $Executable -Broker $Broker -Publisher $Identity.Publisher -DisplayName $Identity.PublisherDisplayName -Version $Version -PackageName $Identity.Name -ProductName $Identity.DisplayName
        Assert-StoreLayout $stage $Identity $Version
        & $pack pack /d $stage /p $package /h SHA256
        if ($LASTEXITCODE -ne 0) { throw 'Windows SDK validation failed for the Store package.' }
        & $pack unpack /p $package /d $unpacked
        if ($LASTEXITCODE -ne 0) { throw 'Could not reopen the Store package.' }
        Assert-EnterprisePayload $stage $unpacked
        Assert-StoreLayout $unpacked $Identity $Version -Unpacked
        # Exercise the final Wails linker settings and companion resolution,
        # without installing the package, opening the UI or signing in.
        $checkArgs = @('--check-store-layout')
        if ($PublisherClientId) { $checkArgs += $PublisherClientId }
        $check = Start-Process -FilePath (Join-Path $unpacked 'Timeline-Downloader.exe') -ArgumentList $checkArgs -WindowStyle Hidden -Wait -PassThru
        if ($check.ExitCode -ne 0) { throw 'The compiled Store app failed its offline layout check.' }
        $report = [ordered]@{
            Purpose = if ($Rehearsal) { 'Rehearsal only. No submission package retained.' } else { 'Partner Center upload only. Pending Microsoft certification.' }
            Identity = $Identity
            PackageVersion = $Version
            ProductVersion = Get-TimelineProductVersion
            PublisherClientId = $PublisherClientId
            Architecture = 'x64'
            SHA256 = (Get-FileHash -LiteralPath $package).Hash.ToLowerInvariant()
            Payload = @(Get-ChildItem -LiteralPath $unpacked -File -Recurse | Sort-Object FullName | ForEach-Object {
                [ordered]@{ Name = [IO.Path]::GetRelativePath($unpacked, $_.FullName); SHA256 = (Get-FileHash -LiteralPath $_.FullName).Hash.ToLowerInvariant() }
            })
        }
        $outPath = if ($Rehearsal) { 'release/store-rehearsal' } else { "release/store/$Version" }
        $out = New-Item -ItemType Directory -Path $outPath -Force
        $report | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath (Join-Path $out.FullName 'verification.json') -Encoding utf8NoBOM
        if (!$Rehearsal) {
            $target = Join-Path $out.FullName $file
            Copy-Item -LiteralPath $package -Destination $target
            if ((Get-FileHash -LiteralPath $target).Hash -ne $report.SHA256) { throw 'Store MSIX copy failed verification.' }
            "$($report.SHA256)  $file" | Set-Content -LiteralPath (Join-Path $out.FullName 'SHA256SUMS.txt') -Encoding ascii
        }
        Write-Output "$($report.Purpose) See $outPath/verification.json"
    } finally {
        $resolved = (Resolve-Path -LiteralPath $temp.FullName).Path
        if ($resolved -eq $temp.FullName -and (Split-Path -Leaf $resolved) -like 'timeline-store-*' -and
            (Split-Path -Parent $resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath())) {
            Remove-Item -LiteralPath $resolved -Recurse -Force
        }
    }
}
