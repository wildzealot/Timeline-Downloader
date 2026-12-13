# Run on a clean verification runner after both independent signing requests.
# -Rehearse always requires unsigned inputs. It can never produce the publish directory.
param([switch]$Rehearse)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    . "$PSScriptRoot/SignPath.ps1"
    . "$PSScriptRoot/Package.ps1"
    $files = @{ helper='Timeline.SignIn.exe'; desktop='Timeline-Downloader.exe' }
    $verified = @{}
    foreach ($component in 'helper','desktop') {
        $name = $files[$component]
        $before = "release/unsigned-$component/$name"
        $after = "release/signed-$component/$name"
        Assert-TimelineMetadata $before $component
        if ($Rehearse) {
            if ((Get-AuthenticodeSignature -LiteralPath $before).Status -ne 'NotSigned') {
                throw "Expected an unsigned rehearsal input for $component."
            }
            $after = $before
            $rejected = $false
            try { Assert-FoundationBinary $before $after $component } catch {
                if ($_.Exception.Message -notlike 'A valid timestamped Authenticode signature is required*') { throw }
                $rejected = $true
            }
            if (!$rejected) { throw "The publication check allowed unsigned $component." }
            Assert-TimelinePayload $before $after
            Write-Host "Confirmed an unsigned $component cannot be released."
        } else {
            Assert-FoundationBinary $before $after $component
        }
        $verified[$component] = (Get-Item -LiteralPath $after).FullName
    }
    [TimelineRelease]::VerifyEmbedded($verified.desktop, $verified.helper)
    if ($Rehearse) {
        $rejected = $false
        try { Assert-TimelinePayload $verified.desktop $verified.helper } catch {
            if ($_.Exception.Message -notlike 'The Windows digest*') { throw }
            $rejected = $true
        }
        if (!$rejected) { throw 'The build comparison accepted different payloads.' }
        $destination = 'release/rehearsal'
    } else {
        $destination = 'release/verified'
    }
    # Never reuse the output of a previous build or rehearsal.
    $out = New-Item -ItemType Directory -Path $destination
    Copy-Item -LiteralPath $verified.desktop,'docs/QUICKSTART.txt','LICENSE','release/metadata/notices.txt' -Destination $out.FullName
    New-TimelineArchive $out.FullName
    if ($Rehearse) {
        Write-Host 'Rehearsal passed. No signing service, release or public upload.'
    } else {
        Write-Host 'Both signed executables and the ZIP passed verification.'
    }
} finally {
    Pop-Location
}
