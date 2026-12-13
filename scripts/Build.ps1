# Run in PowerShell 7 on Windows x64. The output stays local.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (-not $IsWindows -or $PSVersionTable.PSVersion -lt [version]'7.4') {
    throw 'Use PowerShell 7.4 or newer on Windows.'
}
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    go mod download
    go mod verify
    npm.cmd --prefix frontend ci --no-fund --no-audit
    & "$PSScriptRoot/Notices.ps1"
    npm.cmd --prefix frontend run build
    go test -count=1 ./...
    go vet ./...
    go run github.com/wailsapp/wails/v2/cmd/wails@v2.17.2 build -s -skipbindings -m -platform windows/amd64 -webview2 browser -trimpath -nocolour
    $out = New-Item -ItemType Directory -Path 'release' -Force
    $exe = 'Timeline-Downloader.exe'
    Copy-Item -LiteralPath "build/bin/$exe" -Destination $out.FullName -Force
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
