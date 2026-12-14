# Maintainer check for the companion download. Nothing in the ZIP requires PowerShell.
[CmdletBinding()]
param([switch]$Rebuild)
$ErrorActionPreference = 'Stop'
$docs = Join-Path $PSScriptRoot '../docs'
$target = Join-Path $docs 'pilot/Timeline-Downloader-0.8.3-Checklist.zip'
$files = [ordered]@{
    'Checklist.html' = Join-Path $docs 'pilot/Checklist.html'
    'timeline.jsonl' = Join-Path $docs 'sample/timeline.jsonl'
}
$sampleHash = '3540bee9a748383425f98a84ce2a30be91fd0198568ab0e6b991bb971e2e380a'
if ((Get-FileHash -LiteralPath $files['timeline.jsonl'] -Algorithm SHA256).Hash -ne $sampleHash) {
    throw 'The sample differs from v0.8.3. Check the expected results before updating the kit.'
}
if ($Rebuild) {
    $buffer = [IO.MemoryStream]::new()
    try {
        $zip = [IO.Compression.ZipArchive]::new($buffer, 'Create', $true)
        try {
            foreach ($name in $files.Keys) {
                $entry = $zip.CreateEntry($name)
                $entry.LastWriteTime = [DateTimeOffset]::new(2026, 12, 14, 0, 0, 0, [TimeSpan]::Zero)
                $stream = $entry.Open()
                try {
                    $bytes = [IO.File]::ReadAllBytes($files[$name])
                    $stream.Write($bytes, 0, $bytes.Length)
                } finally { $stream.Dispose() }
            }
        } finally { $zip.Dispose() }
        [IO.File]::WriteAllBytes($target, $buffer.ToArray())
    } finally { $buffer.Dispose() }
}
$zip = [IO.Compression.ZipFile]::OpenRead($target)
try {
    if ($zip.Entries.Count -ne $files.Count) { throw 'Unexpected file count in the checklist ZIP.' }
    foreach ($name in $files.Keys) {
        $entry = $zip.GetEntry($name)
        if (!$entry) { throw "Missing checklist file $name." }
        $stream = $entry.Open()
        try {
            $actual = Get-FileHash -InputStream $stream -Algorithm SHA256
            $expected = Get-FileHash -LiteralPath $files[$name] -Algorithm SHA256
            if ($actual.Hash -ne $expected.Hash) { throw "Outdated $name. Rebuild with -Rebuild." }
        } finally { $stream.Dispose() }
    }
} finally { $zip.Dispose() }
Write-Host 'The two checklist files match their sources and the sample matches v0.8.3.'
