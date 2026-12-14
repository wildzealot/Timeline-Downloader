# Loaded at the exact workflow revision. The signing jobs and publication
# job never share a checkout or signing credentials.
function Invoke-TimelineReleaseGitHub {
    gh @args
    if ($LASTEXITCODE -ne 0) { throw 'GitHub release request failed.' }
}

function Get-TimelineReleaseSignature([string]$Path) {
    Get-AuthenticodeSignature -LiteralPath $Path
}

function Assert-TimelineReleaseSource([string]$Repository, [string]$Revision, [string]$Tag) {
    $head = Invoke-TimelineReleaseGitHub api "repos/$Repository/commits/main" --jq .sha
    if ($head -cne $Revision) { throw 'Main changed during review. Start a new run.' }
    $existing = Invoke-TimelineReleaseGitHub api "repos/$Repository/git/matching-refs/tags/$Tag" --jq '.[].ref'
    if ($existing -ccontains "refs/tags/$Tag") { throw 'Refusing to reuse a release tag.' }
}

function Get-CheckedTimelineRelease([string]$Repository, [string]$Tag, [string]$Revision, [hashtable]$Hashes, [long]$PublishedId = 0, [switch]$Stable) {
    $fields = 'databaseId,tagName,isDraft,isPrerelease,targetCommitish,assets,url'
    $release = Invoke-TimelineReleaseGitHub release view $Tag --repo $Repository --json $fields | ConvertFrom-Json
    $expectDraft = $PublishedId -eq 0
    if ($release.tagName -cne $Tag -or $release.databaseId -notmatch '^[1-9][0-9]*$' -or
        (!$expectDraft -and $release.databaseId -ne $PublishedId) -or
        $release.isDraft -isnot [bool] -or $release.isDraft -ne $expectDraft -or
        $release.isPrerelease -isnot [bool] -or $release.isPrerelease -ne (!$Stable) -or
        $release.targetCommitish -cne $Revision -or $release.assets.Count -ne $Hashes.Count) {
        throw 'Unexpected GitHub release state. Review the release before continuing.'
    }
    foreach ($file in $Hashes.Keys) {
        $asset = @($release.assets | Where-Object name -CEQ $file)
        if ($asset.Count -ne 1 -or $asset[0].state -cne 'uploaded' -or
            $asset[0].digest -cne "sha256:$($Hashes[$file])") {
            throw "Remote checksum mismatch for $file. Review the release."
        }
    }
    return $release
}

# Run from the candidate directory. Only the verified file allowlist is uploaded.
function Publish-TimelinePreview {
    param(
        [string]$Mode, [string]$Tag, [string]$Repository, [string]$Revision,
        [string]$RunId, [string]$RunNumber, [string]$Attempt
    )
    $ErrorActionPreference = 'Stop'
    $PSNativeCommandUseErrorActionPreference = $true
    if ($Mode -cnotin 'signed-draft','signed-prerelease' -or $Attempt -cne '1' -or
        $Repository -cne 'wildzealot/Timeline-Downloader' -or $Revision -cnotmatch '^[0-9a-f]{40}$' -or
        $RunId -notmatch '^[1-9][0-9]*$' -or $RunNumber -notmatch '^[1-9][0-9]*$' -or
        $Tag -cnotmatch ('^v[0-9]+\.[0-9]+\.[0-9]+-preview\.signed\.' + $RunNumber + '$')) {
        throw 'Start a new signed run on the original repository.'
    }
    $paths = @('Timeline-Downloader.exe','Timeline-Downloader-windows-x64.zip','SHA256SUMS.txt')
    $hashes = @{}
    foreach ($file in $paths) {
        $hashes[$file] = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
    }
    $manifest = @(Get-Content -LiteralPath 'SHA256SUMS.txt')
    if ($manifest.Count -ne 2) { throw 'Unexpected checksum manifest.' }
    foreach ($file in $paths[0..1]) {
        if ($manifest -cnotcontains "$($hashes[$file])  $file") { throw "Checksum mismatch for $file." }
    }
    $signature = Get-TimelineReleaseSignature $paths[0]
    if ($signature.Status -ne 'Valid' -or $signature.SignatureType -ne 'Authenticode' -or
        !$signature.SignerCertificate -or !$signature.TimeStamperCertificate -or
        $signature.SignerCertificate.GetNameInfo('SimpleName',$false) -cne 'SignPath Foundation') {
        throw 'Unexpected signature on release download.'
    }
    $repo = "https://github.com/$Repository"
    $code = "$repo/blob/$Revision"
    $notes = @"
Timeline Downloader for Windows x64 lets incident responders investigate Microsoft Defender XDR events, alerts and incidents. Choose the EXE for the portable app or the ZIP for the app and quick start. Compare your download with SHA256SUMS.txt and verify the publisher in Windows file properties.

Both the app and its embedded Windows sign-in helper are signed. Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org/).

An approved Entra desktop registration and delegated permissions are required for Microsoft access. Historical results depend on data available to the signed-in analyst. Follow your organization's deployment policy.

[User guide]($code/README.md) · [Code signing policy]($code/docs/CODE_SIGNING.md) · [Privacy]($code/docs/PRIVACY.md) · [Build]($repo/actions/runs/$RunId)
"@
    Assert-TimelineReleaseSource $Repository $Revision $Tag
    # A local checkout may have an upstream remote selected by the GitHub CLI.
    # Pin every release command to the repository validated above.
    Invoke-TimelineReleaseGitHub release create $Tag --repo $Repository --draft --prerelease --target $Revision --title "Timeline Downloader $Tag for Windows" --notes $notes @paths | Out-Host
    $draft = Get-CheckedTimelineRelease $Repository $Tag $Revision $hashes
    # The main branch or tag may have changed while large assets were uploading.
    Assert-TimelineReleaseSource $Repository $Revision $Tag
    if ($Mode -ceq 'signed-draft') {
        return "Prepared [verified draft]($($draft.url)) for manual publication."
    }
    # Publish the checked draft by its immutable ID, then verify the public files.
    Invoke-TimelineReleaseGitHub api --method PATCH "repos/$Repository/releases/$($draft.databaseId)" -F draft=false -F prerelease=true --silent
    $published = Get-CheckedTimelineRelease $Repository $Tag $Revision $hashes $draft.databaseId
    $sha = Invoke-TimelineReleaseGitHub api "repos/$Repository/commits/$Tag" --jq .sha
    if ($sha -cne $Revision) { throw 'Check the published tag and release.' }
    return "Published [verified Windows prerelease]($($published.url))"
}
