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
    $tools = Get-EnterpriseTools
    $temp = [IO.Directory]::CreateTempSubdirectory('timeline-validation-')
    $package = Join-Path $temp.FullName 'validation.msix'
    $layout = Join-Path $temp.FullName 'layout'
    $unpacked = Join-Path $temp.FullName 'unpacked'
    try {
        $version = (Get-Content -Raw -LiteralPath wails.json | ConvertFrom-Json).info.productVersion + '.0'
        New-EnterpriseLayout $layout 'release/Timeline-Downloader.exe' 'internal/winlogin/payload/Timeline.SignIn.exe' 'CN=Test & Validation' 'Test & Validation' $version
        $pack = Join-Path $tools 'MakeAppx.exe'
        & $pack pack /d $layout /p $package /h SHA256
        & $pack unpack /p $package /d $unpacked
        foreach ($item in Get-ChildItem -LiteralPath $layout -File -Recurse) {
            $dest = Join-Path $unpacked ([IO.Path]::GetRelativePath($layout, $item.FullName))
            if ((Get-FileHash -LiteralPath $item.FullName).Hash -ne (Get-FileHash -LiteralPath $dest).Hash) {
                throw "Round-trip hash mismatch for $($item.Name)."
            }
        }
        Write-Output 'Registration lock, signing requirement, MSIX layout and unpacked hashes passed. No installer was signed or installed.'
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
