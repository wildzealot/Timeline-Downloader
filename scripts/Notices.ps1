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
    $assets = Get-Content 'windows-sso/obj/project.assets.json' -Raw | ConvertFrom-Json -AsHashtable
    $cache = @($assets.packageFolders.Keys)[0]
    $lock = (Get-Content 'windows-sso/packages.lock.json' -Raw | ConvertFrom-Json -AsHashtable).dependencies['net10.0-windows7.0']
    $interop = $lock['Microsoft.Identity.Client.NativeInterop'].resolved
    $license = Join-Path $cache "microsoft.identity.client.nativeinterop/$interop/LICENSE"
    if ((Get-Content $license -First 1) -ne 'MIT License') { throw 'Review the updated native interop license before packaging.' }
    foreach ($name in @('Microsoft.Identity.Client','Microsoft.Identity.Client.Broker','Microsoft.Identity.Client.NativeInterop','Microsoft.IdentityModel.Abstractions')) {
        Add-ProjectNotice "$name $($lock[$name].resolved)" $license
    }
    $runtime = $assets.project.frameworks.Values | ForEach-Object { $_.downloadDependencies } | Where-Object name -eq 'Microsoft.NETCore.App.Runtime.win-x64' | Select-Object -First 1
    if (!$runtime) { throw 'Cannot identify the embedded .NET runtime for notices.' }
    $runtimeVersion = $runtime.version.TrimStart('[').Split(',')[0]
    foreach ($file in @('LICENSE.TXT','THIRD-PARTY-NOTICES.TXT')) {
        Add-ProjectNotice ".NET runtime $runtimeVersion / $file" (Join-Path $cache "microsoft.netcore.app.runtime.win-x64/$runtimeVersion/$file")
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
