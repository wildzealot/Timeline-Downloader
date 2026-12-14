# Run in PowerShell 7 on Windows x64. The output stays local.
param(
    [ValidateSet('Full','Helper','Desktop')][string]$Stage = 'Full',
    [switch]$SignPath,
    [switch]$Enterprise,
    [string]$StoreIdentity,
    [switch]$StoreRehearsal,
    [switch]$OrganizationSetup,
    [string]$PublisherClientId,
    [string]$PublicClientId,
    [string]$DirectoryId,
    [string]$SigningThumbprint,
    [uri]$TimestampServer
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$storeBuild = $PSBoundParameters.ContainsKey('StoreIdentity') -or $StoreRehearsal
if ($OrganizationSetup -and ($Stage -ne 'Full' -or $SignPath -or $Enterprise -or $PSBoundParameters.ContainsKey('PublisherClientId') -or $DirectoryId -or $PublicClientId)) {
    throw 'OrganizationSetup selects the editable setup wizard. Do not combine it with other registration or staged build options.'
}
# This is the public desktop client identifier. No home directory ID or
# credentials are embedded. Keep private and staged packages independent.
if (!$PSBoundParameters.ContainsKey('PublisherClientId') -and $Stage -eq 'Full' -and
        !$OrganizationSetup -and !$Enterprise -and !$SignPath -and !$PublicClientId -and !$DirectoryId) {
    $PublisherClientId = '0847683c-36fc-43e6-8da9-9f1fc168e801'
}
if ($PSBoundParameters.ContainsKey('PublisherClientId') -or $PublisherClientId) {
    if ($Enterprise -or $SignPath -or $Stage -ne 'Full' -or $DirectoryId -or $PublicClientId) {
        throw 'Publisher sign-in cannot be combined with a private registration, enterprise or staged release.'
    }
    if ($PublisherClientId -notmatch '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\z' -or
        [guid]$PublisherClientId -eq [guid]::Empty -or $PublisherClientId -eq '00000003-0000-0000-c000-000000000000') {
        throw 'Supply the approved multitenant Application (client) ID for Timeline Downloader.'
    }
    $PublisherClientId = $PublisherClientId.ToLowerInvariant()
}
if ($storeBuild) {
    if ($Stage -ne 'Full' -or $SignPath -or $Enterprise -or $PublicClientId -or $DirectoryId -or $SigningThumbprint -or $TimestampServer) {
        throw 'Store builds cannot include private signing options, other release channels or a preconfigured tenant.'
    }
    if ($PSBoundParameters.ContainsKey('StoreIdentity')) {
        if ($StoreRehearsal -or !$StoreIdentity) { throw 'Choose either StoreIdentity with a JSON path or StoreRehearsal.' }
        $StoreIdentity = (Resolve-Path -LiteralPath $StoreIdentity -ErrorAction Stop).Path
    }
}
if (-not $IsWindows -or $PSVersionTable.PSVersion -lt [version]'7.4') {
    throw 'Use PowerShell 7.4 or newer on Windows.'
}
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    . "$PSScriptRoot/Package.ps1"
    . "$PSScriptRoot/SignPath.ps1"
    if ($Stage -ne 'Full' -and ($Enterprise -or $PublicClientId -or $DirectoryId -or $SigningThumbprint -or $TimestampServer)) {
        throw 'The staged public build cannot include a tenant, registration or private signing options.'
    }
    if ($SignPath -and $Stage -ne 'Desktop') { throw 'Use SignPath only with the Desktop stage.' }
    $extra = @()
    if ($Enterprise -and (!$PublicClientId -or !$DirectoryId -or $DirectoryId -eq 'organizations' -or !$SigningThumbprint -or !$TimestampServer)) {
        throw 'Enterprise packages require tenant and client GUIDs, a trusted signing certificate and a timestamp URL.'
    }
    if ($PublicClientId -or $DirectoryId) {
        $guidPattern = '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'
        if ($PublicClientId -notmatch $guidPattern -or ($DirectoryId -notmatch $guidPattern -and $DirectoryId -cne 'organizations')) {
            throw 'Specify an approved public client GUID with its directory GUID or organizations.'
        }
        $extra = @('-ldflags', "-X timeline-downloader/internal/winlogin.publicClient=$PublicClientId -X timeline-downloader/internal/winlogin.publicTenant=$DirectoryId")
    }
    if ($Enterprise) {
        if ([guid]$PublicClientId -eq [guid]::Empty -or [guid]$DirectoryId -eq [guid]::Empty) {
            throw 'Enterprise packages require nonempty GUIDs.'
        }
        $extra[1] += ' -X timeline-downloader/internal/winlogin.enterprise=true'
    }
    if ($SigningThumbprint) {
        if ($SigningThumbprint -notmatch '^[a-f0-9]{40}$' -or !$TimestampServer -or $TimestampServer.Scheme -notin 'http','https') {
            throw 'Specify the code signing thumbprint and an approved timestamp server URL.'
        }
        $certificate = Get-ChildItem -CodeSigningCert -Path Cert:\CurrentUser\My | Where-Object Thumbprint -eq $SigningThumbprint
        if (!$certificate.HasPrivateKey) { throw 'The selected Windows code signing certificate is unavailable.' }
    }
    if ($Enterprise) {
        if (!$certificate.Verify()) { throw 'The selected signing certificate must be valid and trusted.' }
        . "$PSScriptRoot/Enterprise.ps1"
        $tools = Get-WindowsPackagingTools
    }
    if ($storeBuild) {
        . "$PSScriptRoot/Enterprise.ps1"
        . "$PSScriptRoot/Store.ps1"
        $identity = Read-StoreIdentity -Path $StoreIdentity -Rehearsal:$StoreRehearsal
        $version = Get-StorePackageVersion
        $tools = Get-WindowsPackagingTools -PackOnly
        $extra = @('-ldflags', '-X timeline-downloader/internal/winlogin.storeBuild=true')
    }
    if ($PublisherClientId) {
        $publisherFlag = "-X timeline-downloader/internal/winlogin.publisherClient=$PublisherClientId"
        if ($storeBuild) { $extra[1] += " $publisherFlag" } else { $extra = @('-ldflags', $publisherFlag) }
    }
    $broker = 'internal/winlogin/payload/Timeline.SignIn.exe'
    Push-Location windows-sso
    try {
        dotnet restore Timeline.SignIn.csproj --locked-mode --source https://api.nuget.org/v3/index.json
        # The desktop runner restores for license generation only. Never
        # republish over the verified artifact returned by SignPath.
        if ($Stage -ne 'Desktop') {
            dotnet publish Timeline.SignIn.csproj -c Release --no-restore -o ../internal/winlogin/payload
        }
    } finally {
        Pop-Location
    }
    if ($Stage -eq 'Desktop') {
        $inputBroker = 'release/unsigned-helper/Timeline.SignIn.exe'
        if ($SignPath) {
            $returned = 'release/signed-helper/Timeline.SignIn.exe'
            Assert-FoundationBinary $inputBroker $returned helper
            $inputBroker = $returned
        }
        Copy-Item -LiteralPath $inputBroker -Destination $broker -Force
    }
    Assert-TimelineMetadata $broker helper
    if ($Enterprise) {
        Set-EnterpriseSignature $tools $broker $SigningThumbprint $TimestampServer
    } elseif ($SigningThumbprint) {
        $signed = Set-AuthenticodeSignature -FilePath $broker -Certificate $certificate -HashAlgorithm SHA256 -TimestampServer $TimestampServer.AbsoluteUri
        if ($signed.Status -ne 'Valid' -or !$signed.TimeStamperCertificate) { throw 'The Windows sign-in component could not be signed.' }
    }
    & $broker --self-test
    if ($Stage -eq 'Helper') { return }
    go mod download
    go mod verify
    npm.cmd --prefix frontend ci --no-fund --no-audit
    node --test frontend/tests/entra.test.mjs frontend/tests/coverage.test.mjs
    & "$PSScriptRoot/Test-EntraSetup.ps1"
    & "$PSScriptRoot/Notices.ps1"
    npm.cmd --prefix frontend run build
    go test -count=1 ./...
    if ($storeBuild -or $PublisherClientId) {
        go test -count=1 -ldflags $extra[1] -run '^(TestStoreBuildPolicy|TestManagedRegistration)$' -v .
    }
    go vet ./...
    go run github.com/wailsapp/wails/v2/cmd/wails@v2.17.2 build -s -skipbindings -m -platform windows/amd64 -webview2 browser -trimpath -nocolour @extra
    $exe = 'Timeline-Downloader.exe'
    Assert-TimelineMetadata "build/bin/$exe" desktop
    [TimelineRelease]::VerifyEmbedded((Get-Item -LiteralPath "build/bin/$exe").FullName, (Get-Item -LiteralPath $broker).FullName)
    & "$PSScriptRoot/Test-Offline.ps1" -Executable "build/bin/$exe"
    if ($storeBuild) {
        New-StorePackage -Tools $tools -Executable "build/bin/$exe" -Broker $broker -Identity $identity -Version $version -Rehearsal:$StoreRehearsal -PublisherClientId $PublisherClientId
        return
    }
    if ($Enterprise) {
        Set-EnterpriseSignature $tools "build/bin/$exe" $SigningThumbprint $TimestampServer
        New-EnterpriseInstaller $tools "build/bin/$exe" $broker $certificate $TimestampServer
        return
    }
    $out = New-Item -ItemType Directory -Path 'release' -Force
    Copy-Item -LiteralPath "build/bin/$exe" -Destination $out.FullName -Force
    if ($SigningThumbprint) {
        $file = Join-Path $out.FullName $exe
        $signature = Set-AuthenticodeSignature -FilePath $file -Certificate $certificate -HashAlgorithm SHA256 -TimestampServer $TimestampServer.AbsoluteUri
        if ($signature.Status -ne 'Valid' -or !$signature.TimeStamperCertificate -or (Get-AuthenticodeSignature -LiteralPath $file).Status -ne 'Valid') {
            throw 'Authenticode signature or timestamp verification failed.'
        }
    }
    Copy-Item -LiteralPath 'docs/QUICKSTART.txt','LICENSE','frontend/src/notices.txt' -Destination $out.FullName -Force
    if ($Stage -eq 'Full') { New-TimelineArchive $out.FullName }
} finally {
    Pop-Location
}
