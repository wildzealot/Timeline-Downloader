# Rebuild the offline license panel from the packages linked into the desktop app.
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $buffer = [System.Text.StringBuilder]::new()
    function Add-ProjectNotice([string]$Name, [string]$Path) {
        $body = [System.IO.File]::ReadAllText((Resolve-Path -LiteralPath $Path).Path)
        [void]$buffer.AppendLine($Name)
        [void]$buffer.AppendLine(('=' * 64))
        [void]$buffer.AppendLine(($body -replace '[ \t]+(?=\r?$)', '').Trim())
        [void]$buffer.AppendLine()
    }
    Add-ProjectNotice 'Timeline Downloader' 'LICENSE'
    Add-ProjectNotice 'Go standard library' (Join-Path (go env GOROOT) 'LICENSE')
    $modules = go list -deps -tags 'desktop,production' -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}' .
    if ($LASTEXITCODE -ne 0) { throw 'Could not inspect Go packages' }
    foreach ($entry in ($modules | Where-Object { $_ } | Sort-Object -Unique)) {
        $name, $version, $dir = $entry.Split('|')
        $files = Get-ChildItem -File -LiteralPath $dir | Where-Object { $_.Name -match '^(LICEN[CS]E|COPYING|NOTICE)([.\-_].*)?$' }
        if (-not $files) { throw "Missing license for $name" }
        foreach ($file in $files) { Add-ProjectNotice "$name $version / $($file.Name)" $file.FullName }
    }
    foreach ($name in @('react','react-dom','scheduler','lucide-react','@fontsource-variable/inter')) {
        $dir = "frontend/node_modules/$name"
        $version = (Get-Content -Raw -LiteralPath "$dir/package.json" | ConvertFrom-Json).version
        Add-ProjectNotice "$name $version" "$dir/LICENSE"
    }
    $text = ($buffer.ToString().Replace("`r`n","`n") -replace '(?m)[ \t]+$', '').TrimEnd() + "`n"
    [System.IO.File]::WriteAllText("$PWD/frontend/src/notices.txt", $text, [System.Text.UTF8Encoding]::new($false))
} finally {
    Pop-Location
}
