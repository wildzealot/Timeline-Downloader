# Package only the files enumerated here. Keep staging artifacts out of the release.
function New-TimelineArchive {
    param([string]$Folder, [switch]$VerifyOnly)
    Push-Location -LiteralPath $Folder
    try {
        $exe = 'Timeline-Downloader.exe'
        $zip = 'Timeline-Downloader-windows-x64.zip'
        $files = @($exe,'QUICKSTART.txt','LICENSE','notices.txt')
        if (!$VerifyOnly) { Compress-Archive -LiteralPath $files -DestinationPath $zip -Force }
        $archive = [IO.Compression.ZipFile]::OpenRead((Get-Item -LiteralPath $zip).FullName)
        try {
            if ($archive.Entries.Count -ne $files.Count) { throw 'Unexpected release ZIP contents.' }
            foreach ($file in $files) {
                $entry = $archive.GetEntry($file)
                if (!$entry) { throw "Missing $file in ZIP." }
                $stream = $entry.Open()
                try {
                    if ((Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne (Get-FileHash -LiteralPath $file).Hash) {
                        throw "Release ZIP content mismatch for $file."
                    }
                } finally { $stream.Dispose() }
            }
        } finally { $archive.Dispose() }
        if ($VerifyOnly) { return }
        $items = foreach ($file in @($exe,$zip)) {
            $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant()
            "$hash  $file"
        }
        $items | Set-Content -Encoding ascii -LiteralPath SHA256SUMS.txt
        $items
    } finally {
        Pop-Location
    }
}
