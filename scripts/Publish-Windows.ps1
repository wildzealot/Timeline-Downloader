# Promote the already tested portable package. A plain invocation only checks local files.
[CmdletBinding()]
param([switch]$Publish)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
. "$PSScriptRoot/Package.ps1"
. "$PSScriptRoot/Publish-SignPath.ps1"

$repo = 'wildzealot/Timeline-Downloader'
Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
try {
    $version = (Get-Content -Raw -LiteralPath wails.json | ConvertFrom-Json).info.productVersion
    if ($version -cnotmatch '^[0-9]+\.[0-9]+\.[0-9]+\z') { throw 'Expected a three-part Windows version.' }
    $tag = "v$version"
    $notes = "docs/releases/$tag.md"
    $body = Get-Content -LiteralPath $notes
    $paths = @('Timeline-Downloader.exe','Timeline-Downloader-windows-x64.zip','SHA256SUMS.txt')
    $exe = Get-Item -LiteralPath "release/$($paths[0])"
    $info = $exe.VersionInfo
    if ($info.ProductVersion -cne "$version.0" -or $info.FileVersion -cne "$version.0" -or
        $info.IsDebug -or $info.IsPreRelease -or $info.ProductName -cne 'Timeline Downloader' -or
        (Get-AuthenticodeSignature -LiteralPath $exe.FullName).Status -ne 'NotSigned') {
        throw 'This release procedure is only for the matching unsigned Windows build.'
    }
    New-TimelineArchive -Folder release -VerifyOnly
    foreach ($source in 'docs/QUICKSTART.txt','LICENSE','frontend/src/notices.txt') {
        $name = Split-Path -Leaf $source
        if ((Get-FileHash -LiteralPath $source).Hash -ne (Get-FileHash -LiteralPath "release/$name").Hash) {
            throw "Stale archive member $name."
        }
    }
    $hashes = @{}
    $manifest = @(Get-Content -LiteralPath release/SHA256SUMS.txt)
    if ($manifest.Count -ne 2) { throw 'Unexpected checksum manifest.' }
    foreach ($path in $paths) {
        $hashes[$path] = (Get-FileHash -LiteralPath "release/$path").Hash.ToLowerInvariant()
        if ($path -ceq 'SHA256SUMS.txt') { continue }
        $line = "$($hashes[$path])  $path"
        if ($manifest -cnotcontains $line -or $body -cnotcontains $line) {
            throw "The tested checksum in $notes, the manifest and $path must agree."
        }
    }
    $guide = Get-Content -Raw -LiteralPath README.md
    foreach ($path in $paths) {
        if (!$guide.Contains("https://github.com/$repo/releases/download/$tag/$path")) {
            throw "Update the user guide download link for $path before publishing."
        }
    }
    if (!$guide.Contains("https://github.com/$repo/releases/tag/$tag") -or
        (Get-Content -LiteralPath 'docs/QUICKSTART.txt' -TotalCount 1) -cne "Timeline Downloader $version | Windows x64" -or
        (Get-Content -Raw -LiteralPath 'frontend/package.json' | ConvertFrom-Json).version -cne $version) {
        throw 'Update the release notes link, quick start and app version before publishing.'
    }
    & "$PSScriptRoot/Test-Offline.ps1" -Executable $exe.FullName
    Write-Host "Verified $tag, the four ZIP members and both release checksums."
    if (!$Publish) { return }

    $revision = git rev-parse HEAD
    $remotes = @(git remote get-url --push --all origin)
    if ($remotes.Count -ne 1 -or $remotes[0] -notin "https://github.com/$repo.git","git@github.com:$repo.git" -or
        (git branch --show-current) -cne 'main' -or (git status --porcelain)) {
        throw 'Publish from a clean main checkout of the official repository.'
    }
    git ls-files --error-unmatch -- $notes | Out-Null
    $current = Invoke-TimelineReleaseGitHub api "repos/$repo/releases/latest" --jq .tag_name
    if ($current -cnotmatch '^v[0-9]+\.[0-9]+\.[0-9]+$' -or [version]$current.Substring(1) -ge [version]$version) {
        throw 'Choose a version newer than the current public release.'
    }
    git -c push.followTags=false push origin "${revision}:refs/heads/main"
    Assert-TimelineReleaseSource $repo $revision $tag
    $assets = $paths | ForEach-Object { "release/$_" }
    Invoke-TimelineReleaseGitHub release create $tag --repo $repo --draft --target $revision --notes-file $notes --title "Timeline Downloader $version for Windows" @assets
    $draft = Get-CheckedTimelineRelease $repo $tag $revision $hashes -Stable
    Assert-TimelineReleaseSource $repo $revision $tag
    Invoke-TimelineReleaseGitHub api --method PATCH "repos/$repo/releases/$($draft.databaseId)" -F draft=false -F prerelease=false -f make_latest=true --silent
    $published = Get-CheckedTimelineRelease $repo $tag $revision $hashes $draft.databaseId -Stable
    $target = Invoke-TimelineReleaseGitHub api "repos/$repo/commits/$tag" --jq .sha
    $latest = Invoke-TimelineReleaseGitHub api "repos/$repo/releases/latest" --jq .id
    if ($target -cne $revision -or $latest -ne $published.databaseId) {
        throw 'Release is public. Check the tag and latest release before sharing.'
    }
    Write-Host "Verified public Windows release $($published.url)"
} finally {
    Pop-Location
}
