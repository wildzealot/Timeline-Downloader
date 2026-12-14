# Run the packaged executable, not a separate test binary. The child only
# receives a temporary local library and writes a fixed status object to stdout.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Executable)
$ErrorActionPreference = 'Stop'
$info = [Diagnostics.ProcessStartInfo]::new((Get-Item -LiteralPath $Executable).FullName)
$info.ArgumentList.Add('--check-offline')
$info.UseShellExecute = $false
$info.CreateNoWindow = $true
$info.WindowStyle = 'Hidden'
$info.RedirectStandardOutput = $true
$temp = [IO.Directory]::CreateTempSubdirectory('timeline-offline-')
$info.Environment['LOCALAPPDATA'] = $temp.FullName
$child = $null
try {
    $child = [Diagnostics.Process]::Start($info)
    $output = $child.StandardOutput.ReadToEndAsync()
    if (!$child.WaitForExit(60000)) {
        $child.Kill()
        $child.WaitForExit()
        throw 'The packaged offline check timed out.'
    }
    $raw = $output.GetAwaiter().GetResult()
    if (!$raw -or $child.ExitCode -ne 0) { throw 'Offline validation failed in the packaged app. Check Readiness.' }
    $result = ConvertFrom-Json -InputObject $raw -AsHashtable
    $expected = 'Import','Investigation','Case','Export','Cleanup'
    if ($result.Count -ne $expected.Count) { throw 'Unexpected offline result schema.' }
    foreach ($field in $expected) {
        if ($result[$field] -cne 'passed') { throw "Offline check failed for $field." }
    }
    $library = Join-Path $temp.FullName 'Timeline Downloader/Collections'
    if (!(Test-Path -LiteralPath $library -PathType Container) -or
        @(Get-ChildItem -LiteralPath $library -Force).Count) { throw 'Offline test library was not cleaned up.' }
    Write-Host "Packaged offline checks passed for $($expected -join ', ')."
} finally {
    if ($child) { $child.Dispose() }
    # Only remove empty directories created for this test.
    foreach ($leaf in 'Timeline Downloader/Collections','Timeline Downloader','.') {
        $path = Join-Path $temp.FullName $leaf
        if (Test-Path -LiteralPath $path -PathType Container) { [IO.Directory]::Delete($path, $false) }
    }
}
