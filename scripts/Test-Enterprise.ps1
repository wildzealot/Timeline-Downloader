# Offline packaging checks. The disposable fixture is never installed or released.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    . "$PSScriptRoot/Enterprise.ps1"
    $client = 'aaaa1111-1111-1111-1111-111111111111'
    $directory = 'bbbb2222-2222-2222-2222-222222222222'
    $policy = "-X timeline-downloader/internal/winlogin.publicClient=$client -X timeline-downloader/internal/winlogin.publicTenant=$directory -X timeline-downloader/internal/winlogin.enterprise=true"
    go test -ldflags $policy -count=1 -run '^TestManagedRegistration$' .
    $rejected = $false
    try {
        & "$PSScriptRoot/Build.ps1" -Enterprise -PublicClientId $client -DirectoryId $directory
    } catch {
        if ($_.Exception.Message -notlike 'Enterprise packages require*') { throw }
        $rejected = $true
    }
    if (!$rejected) { throw 'Enterprise build allowed missing signing inputs.' }
    $tools = Get-WindowsPackagingTools
    $temp = [IO.Directory]::CreateTempSubdirectory('timeline-validation-')
    try {
        $version = (Get-Content -Raw -LiteralPath wails.json | ConvertFrom-Json).info.productVersion + '.0'
        $pack = Join-Path $tools 'MakeAppx.exe'
        $priorVersion = '0.5.0.0'
        # Use the same synthetic publisher and current executables for both version fixtures.
        foreach ($v in $priorVersion,$version) {
            $package = Join-Path $temp.FullName "$v.msix"
            $layout = Join-Path $temp.FullName "layout-$v"
            $unpacked = Join-Path $temp.FullName "unpacked-$v"
            New-WindowsPackageLayout $layout 'release/Timeline-Downloader.exe' 'internal/winlogin/payload/Timeline.SignIn.exe' 'CN=Test & Validation' 'Test & Validation' $v
            & $pack pack /d $layout /p $package /h SHA256
            & $pack unpack /p $package /d $unpacked
            Assert-EnterprisePayload $layout $unpacked
        }
        $old = Join-Path $temp.FullName "unpacked-$priorVersion/AppxManifest.xml"
        $new = Join-Path $unpacked 'AppxManifest.xml'
        Assert-EnterpriseUpgrade $old $new
        function Assert-ValidationRejection([scriptblock]$Action, [string]$Expected) {
            try { & $Action } catch {
                if ($_.Exception.Message -like $Expected) { return }
                throw
            }
            throw "Expected rejection matching $Expected."
        }
        Assert-ValidationRejection { Assert-EnterpriseUpgrade $new $new } 'An in-place upgrade*'
        Assert-ValidationRejection { Assert-EnterpriseUpgrade $new $old } 'An in-place upgrade*'
        $changed = Join-Path $temp.FullName 'changed.xml'
        $manifest = [xml](Get-Content -Raw -LiteralPath $new)
        $manifest.Package.Identity.Publisher = 'CN=Different'
        $manifest.Save($changed)
        Assert-ValidationRejection { Assert-EnterpriseUpgrade $old $changed } 'Package identity changed at Publisher*'
        $notice = Join-Path $unpacked 'QUICKSTART.txt'
        Add-Content -LiteralPath $notice -Value 'fixture'
        Assert-ValidationRejection { Assert-EnterprisePayload $layout $unpacked } 'Package content mismatch*'
        $restored = Join-Path $temp.FullName 'restored'
        & $pack unpack /p $package /d $restored
        Assert-EnterprisePayload $layout $restored
        # Test the read-only pilot check with scoped fixture responses. No Windows
        # installation or certificate store is modified.
        & {
            $fixture = [pscustomobject]@{ Version=$version; Architecture='X64'; Status='Ok'; InstallLocation=$restored; Publisher='CN=Test & Validation' }
            $thumb = 'A' * 40
            $fixtureSignature = [pscustomobject]@{
                Status='Valid'
                TimeStamperCertificate=$true
                SignerCertificate=[pscustomobject]@{ Thumbprint=$thumb; Subject=$fixture.Publisher }
            }
            function Get-AppxPackage([string]$Name) { if ($Name -eq 'TimelineDownloader.Desktop') { $fixture } }
            function Get-AuthenticodeSignature([string]$LiteralPath) {
                if (Test-Path -LiteralPath $LiteralPath -PathType Leaf) { $fixtureSignature }
            }
            $check = Join-Path $PSScriptRoot 'Test-ManagedInstallation.ps1'
            $result = @(& $check -ExpectedVersion $version -SigningThumbprint $thumb)
            if ($result.Count -ne 2 -or !$result[1].SHA256 -or $result[0].PackageComparison -ne 'Not checked') {
                throw 'Managed application check failed.'
            }
            $comparison = @{
                ExpectedVersion = $version
                SigningThumbprint = $thumb
                ApprovedPackage = $package
                PackageSHA256 = (Get-FileHash -LiteralPath $package -Algorithm SHA256).Hash
            }
            $verified = @(& $check @comparison)
            if ($verified.Count -ne 2 -or @($verified | Where-Object PackageComparison -ne 'Matched').Count) {
                throw 'Installed payload verification failed.'
            }
            $wrong = $comparison.Clone()
            $wrong.PackageSHA256 = '0' * 64
            Assert-ValidationRejection { & $check @wrong } 'The MSIX does not match*'
            foreach ($name in 'Timeline-Downloader.exe','Timeline.SignIn.exe') {
                # Simulate another build with the same signer and version.
                $path = Join-Path $restored $name
                try {
                    [IO.File]::AppendAllText($path, 'changed')
                    Assert-ValidationRejection { & $check @comparison } "Installed file $name differs*"
                } finally {
                    Copy-Item -LiteralPath (Join-Path $layout $name) -Destination $path -Force
                }
            }
            Assert-EnterprisePayload $layout $restored
            Assert-ValidationRejection { & $check -ExpectedVersion $priorVersion -SigningThumbprint $thumb } 'The installed package version*'
            Assert-ValidationRejection { & $check -ExpectedVersion $version -SigningThumbprint ('B' * 40) } 'Check the approved signer*'
            $fixtureSignature.TimeStamperCertificate = $null
            Assert-ValidationRejection { & $check -ExpectedVersion $version -SigningThumbprint $thumb } 'Check the approved signer*'
        }
        Write-Output 'Registration lock, signing requirement, MSIX and installed file hashes, upgrade identity, downgrade and change rejection, and extraction recovery passed. No installer was signed or installed.'
    } finally {
        $resolved = (Resolve-Path -LiteralPath $temp.FullName).Path
        if ($resolved -eq $temp.FullName -and (Split-Path -Leaf $resolved) -like 'timeline-validation-*' -and
            (Split-Path -Parent $resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath())) {
            Remove-Item -LiteralPath $resolved -Recurse -Force
        }
    }
} finally {
    Pop-Location
}
