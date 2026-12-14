# Offline control-flow tests. Only the signature lookup and GitHub transport
# use fixtures. The production script performs the real file and digest checks.
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/Publish-SignPath.ps1"
$request = @{
    Mode='signed-prerelease'; Tag='v0.6.0-preview.signed.12'
    Repository='wildzealot/Timeline-Downloader'; Revision=('a' * 40)
    RunId='123'; RunNumber='12'; Attempt='1'
}
$files = @('Timeline-Downloader.exe','Timeline-Downloader-windows-x64.zip','SHA256SUMS.txt')

function Get-TimelineReleaseSignature([string]$Path) {
    if ($Path -cne $files[0]) { throw 'Unexpected signature lookup.' }
    $cert = [pscustomobject]@{ Name = if ($case -eq 'publisher') { 'Other' } else { 'SignPath Foundation' } }
    $cert | Add-Member -MemberType ScriptMethod -Name GetNameInfo -Value { $this.Name }
    [pscustomobject]@{
        Status = if ($case -eq 'unsigned') { 'NotSigned' } else { 'Valid' }
        SignatureType = 'Authenticode'
        TimeStamperCertificate = ($case -ne 'timestamp')
        SignerCertificate = $cert
    }
}

function Invoke-TimelineReleaseGitHub {
    $prefix = "repos/$($request.Repository)"
    if ($args[0] -eq 'release' -and ($args[3] -cne '--repo' -or $args[4] -cne $request.Repository)) {
        throw 'Release commands must specify the reviewed repository.'
    }
    switch ("$($args[0]) $($args[1])") {
        "api $prefix/commits/main" {
            if ($case -eq 'stale' -or ($state.Created -and $case -eq 'moved')) { return 'changed' }
            return $request.Revision
        }
        "api $prefix/git/matching-refs/tags/$($request.Tag)" {
            if ($case -eq 'existing' -or ($state.Created -and $case -eq 'claimed')) {
                return "refs/tags/$($request.Tag)"
            }
            return "refs/tags/$($request.Tag)0"
        }
        'release create' {
            if ($state.Created -or $args[2] -cne $request.Tag -or !$args.Contains('--draft') -or
                !$args.Contains('--prerelease') -or !$args.Contains($request.Revision) -or
                ($args[-3..-1] -join '|') -cne ($files -join '|')) { throw 'Wrong staging request.' }
            $state.Created = $true
            return
        }
        'release view' {
            if (!$state.Created -or $args[2] -cne $request.Tag) { throw 'Unexpected release lookup.' }
            $assets = @(foreach ($name in $files) {
                $digest = (Get-FileHash -LiteralPath $name).Hash.ToLowerInvariant()
                if (($case -eq 'upload' -or ($state.Published -and $case -eq 'publicBytes')) -and $name -eq $files[1]) {
                    $digest = 'mismatch'
                }
                @{name=$name; digest="sha256:$digest"; state='uploaded'}
            })
            if ($case -eq 'missing') { $assets = $assets[0..1] }
            return (@{
                databaseId = if ($state.Published -and $case -eq 'differentRelease') { 2 } else { 1 }
                isDraft = !$state.Published
                isPrerelease = ($case -ne 'stable' -and $request.Tag -ne 'v1.2.3') -or $case -eq 'wrongChannel'
                targetCommitish = if ($case -eq 'target') { 'changed' } else { $request.Revision }
                assets=$assets; tagName=$request.Tag; url='https://example.invalid/release'
            } | ConvertTo-Json -Depth 4)
        }
        'api --method' {
            if (!$state.Created -or $state.Published -or $args[2] -cne 'PATCH' -or
                $args[3] -cne "$prefix/releases/1" -or !$args.Contains('draft=false') -or
                !$args.Contains('prerelease=true')) { throw 'Unexpected publication request.' }
            $state.Published = $true
            return
        }
        "api $prefix/commits/$($request.Tag)" {
            if (!$state.Published) { throw 'Unexpected tag lookup.' }
            if ($case -eq 'wrongTag') { return 'changed' }
            return $request.Revision
        }
        default { throw 'Unexpected GitHub request.' }
    }
}

$before = [ordered]@{
    rehearsal='Start a new signed*'; rerun='Start a new signed*'; badTag='Start a new signed*'
    otherRepo='Start a new signed*'
    corrupt='Checksum mismatch*'; unsigned='Unexpected signature*'; publisher='Unexpected signature*'
    timestamp='Unexpected signature*'; stale='Main changed*'; existing='Refusing to reuse*'
}
$staged = [ordered]@{
    draft=''; moved='Main changed*'; claimed='Refusing to reuse*'; upload='Remote checksum*'
    missing='Unexpected GitHub*'; target='Unexpected GitHub*'; stable='Unexpected GitHub*'
}
$public = [ordered]@{
    publish=''; publicBytes='Remote checksum*'; differentRelease='Unexpected GitHub*'; wrongTag='Check the published tag*'
}
$temp = [IO.Directory]::CreateTempSubdirectory('timeline-release-check-')
Push-Location -LiteralPath $temp.FullName
try {
    foreach ($file in $files[0..1]) { Set-Content -LiteralPath $file -Value "Fixture $file" }
    $sums = foreach ($file in $files[0..1]) {
        "$((Get-FileHash -LiteralPath $file).Hash.ToLowerInvariant())  $file"
    }
    foreach ($group in $before,$staged,$public) {
        foreach ($case in $group.Keys) {
            $state = @{Created=$false; Published=$false}
            $params = $request.Clone()
            $sums | Set-Content -LiteralPath $files[2] -Encoding ascii
            switch ($case) {
                'draft' { $params.Mode = 'signed-draft' }
                'rehearsal' { $params.Mode = 'rehearse' }
                'rerun' { $params.Attempt = '2' }
                'badTag' { $params.RunNumber = '1' }
                'otherRepo' { $params.Repository = 'example/other' }
                'corrupt' { $sums -replace '^[0-9a-f]+ ', 'bad ' | Set-Content -LiteralPath $files[2] }
            }
            $failure = ''
            try { $message = Publish-TimelinePreview @params } catch { $failure = $_.Exception.Message }
            if ($failure -notlike $group[$case] -or $state.Created -ne ($group -ne $before) -or
                $state.Published -ne ($group -eq $public) -or (!$failure -and !$message)) {
                throw "Unexpected outcome in $case. Created $($state.Created), published $($state.Published). $failure"
            }
            Write-Host "Offline release scenario passed — $case"
        }
    }
    # The normal Windows release uses the same remote checks with the opposite
    # prerelease flag. Exercise both sides of the draft-to-public transition.
    $request.Tag = 'v1.2.3'
    $hashes = @{}
    foreach ($file in $files) { $hashes[$file] = (Get-FileHash -LiteralPath $file).Hash.ToLowerInvariant() }
    foreach ($case in 'draft','publish','wrongChannel','upload','publicBytes','differentRelease') {
        $state = @{ Created=$true; Published=($case -in 'publish','publicBytes','differentRelease') }
        $id = [long]$state.Published
        $failure = ''
        try {
            $null = Get-CheckedTimelineRelease $request.Repository $request.Tag $request.Revision $hashes $id -Stable
        } catch { $failure = $_.Exception.Message }
        $expected = switch ($case) {
            { $_ -in 'draft','publish' } { '' }
            { $_ -in 'upload','publicBytes' } { 'Remote checksum mismatch*' }
            default { 'Unexpected GitHub release state*' }
        }
        if ($failure -notlike $expected) { throw "Unexpected Windows release outcome for $case. $failure" }
        Write-Host "Offline Windows release scenario passed — $case"
    }
} finally {
    Pop-Location
    $resolved = (Resolve-Path -LiteralPath $temp.FullName).Path
    if ($resolved -eq $temp.FullName -and (Split-Path -Leaf $resolved) -like 'timeline-release-check-*' -and
        (Split-Path -Parent $resolved) -eq [IO.Path]::TrimEndingDirectorySeparator([IO.Path]::GetTempPath())) {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
