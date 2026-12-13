# Run in PowerShell 7 on Windows x64. The output stays local.
param(
    [switch]$Enterprise,
    [string]$PublicClientId,
    [string]$DirectoryId,
    [string]$SigningThumbprint,
    [uri]$TimestampServer
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (-not $IsWindows -or $PSVersionTable.PSVersion -lt [version]'7.4') {
    throw 'Use PowerShell 7.4 or newer on Windows.'
}
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $extra = @()
    if ($Enterprise -and (!$PublicClientId -or !$DirectoryId -or $DirectoryId -eq 'organizations' -or !$SigningThumbprint -or !$TimestampServer)) {
        throw 'Enterprise packages require tenant and client GUIDs, a trusted signing certificate and a timestamp URL.'
    }
    if ($PublicClientId -or $DirectoryId) {
        $guidPattern = '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'
        if ($PublicClientId -notmatch $guidPattern -or ($DirectoryId -notmatch $guidPattern -and $DirectoryId -cne 'organizations')) {
            throw 'Specify an approved public client GUID with its directory GUID or organizations.'
        }
        $extra = @('-ldflags', "-X timeline-downloader/internal/winlogin.publicClient=$PublicClientId -X timeline-downloader/internal/winlogin.publicTenant=$DirectoryId")
    }
    if ($Enterprise) {
        if ([guid]$PublicClientId -eq [guid]::Empty -or [guid]$DirectoryId -eq [guid]::Empty) {
            throw 'Enterprise packages require nonempty GUIDs.'
        }
        $extra[1] += ' -X timeline-downloader/internal/winlogin.enterprise=true'
    }
    if ($SigningThumbprint) {
        if ($SigningThumbprint -notmatch '^[a-f0-9]{40}$' -or !$TimestampServer -or $TimestampServer.Scheme -notin 'http','https') {
            throw 'Specify the code signing thumbprint and an approved timestamp server URL.'
        }
        $certificate = Get-ChildItem -CodeSigningCert -Path Cert:\CurrentUser\My | Where-Object Thumbprint -eq $SigningThumbprint
        if (!$certificate.HasPrivateKey) { throw 'The selected Windows code signing certificate is unavailable.' }
    }
    if ($Enterprise) {
        if (!$certificate.Verify()) { throw 'The selected signing certificate must be valid and trusted.' }
        . "$PSScriptRoot/Enterprise.ps1"
        $tools = Get-EnterpriseTools
    }
    $broker = 'internal/winlogin/payload/Timeline.SignIn.exe'
    Push-Location windows-sso
    try {
        dotnet restore Timeline.SignIn.csproj --locked-mode --source https://api.nuget.org/v3/index.json
        dotnet publish Timeline.SignIn.csproj -c Release --no-restore -o ../internal/winlogin/payload
    } finally {
        Pop-Location
    }
    if (!(Test-Path -LiteralPath $broker)) { throw 'Missing Windows sign-in component.' }
    if ($Enterprise) {
        Set-EnterpriseSignature $tools $broker $SigningThumbprint $TimestampServer
    } elseif ($SigningThumbprint) {
        $signed = Set-AuthenticodeSignature -FilePath $broker -Certificate $certificate -HashAlgorithm SHA256 -TimestampServer $TimestampServer.AbsoluteUri
        if ($signed.Status -ne 'Valid' -or !$signed.TimeStamperCertificate) { throw 'The Windows sign-in component could not be signed.' }
    }
    & $broker --self-test
    go mod download
    go mod verify
    npm.cmd --prefix frontend ci --no-fund --no-audit
    & "$PSScriptRoot/Notices.ps1"
    npm.cmd --prefix frontend run build
    go test -count=1 ./...
    go vet ./...
    go run github.com/wailsapp/wails/v2/cmd/wails@v2.17.2 build -s -skipbindings -m -platform windows/amd64 -webview2 browser -trimpath -nocolour @extra
    $exe = 'Timeline-Downloader.exe'
    if ($Enterprise) {
        Set-EnterpriseSignature $tools "build/bin/$exe" $SigningThumbprint $TimestampServer
        New-EnterpriseInstaller $tools "build/bin/$exe" $broker $certificate $TimestampServer
        return
    }
    $out = New-Item -ItemType Directory -Path 'release' -Force
    Copy-Item -LiteralPath "build/bin/$exe" -Destination $out.FullName -Force
    if ($SigningThumbprint) {
        $file = Join-Path $out.FullName $exe
        $signature = Set-AuthenticodeSignature -FilePath $file -Certificate $certificate -HashAlgorithm SHA256 -TimestampServer $TimestampServer.AbsoluteUri
        if ($signature.Status -ne 'Valid' -or !$signature.TimeStamperCertificate -or (Get-AuthenticodeSignature -LiteralPath $file).Status -ne 'Valid') {
            throw 'Authenticode signature or timestamp verification failed.'
        }
    }
    Copy-Item -LiteralPath 'docs/QUICKSTART.txt','LICENSE','frontend/src/notices.txt' -Destination $out.FullName -Force
    Push-Location $out.FullName
    try {
        $zip = 'Timeline-Downloader-windows-x64.zip'
        Compress-Archive -LiteralPath $exe,'QUICKSTART.txt','LICENSE','notices.txt' -DestinationPath $zip -Force
        $items = foreach ($file in @($exe,$zip)) {
            $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant()
            "$hash  $file"
        }
        $items | Set-Content -Encoding ascii -LiteralPath SHA256SUMS.txt
        $items
    } finally {
        Pop-Location
    }
} finally {
    Pop-Location
}
