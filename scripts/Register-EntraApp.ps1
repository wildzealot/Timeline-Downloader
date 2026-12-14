#Requires -Version 7.4
# Optional, administrator-run setup for the Microsoft public cloud.
# No client credential, directory role, consent grant or analyst data is created.
[CmdletBinding(SupportsShouldProcess, ConfirmImpact='High')]
param(
    [Parameter(Mandatory)][guid]$TenantId,
    [ValidateSet('Windows','Browser')][string]$SignInMethod='Windows',
    [switch]$MultitenantPublisher,
    [switch]$Create
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if ($TenantId -eq [guid]::Empty) { throw 'Use the Directory (tenant) ID from Entra Overview.' }
if ($MultitenantPublisher -and $PSBoundParameters.ContainsKey('SignInMethod')) {
    throw 'The publisher registration supports both Windows and browser sign-in. Omit SignInMethod.'
}
$audience = if ($MultitenantPublisher) { 'AzureADMultipleOrgs' } else { 'AzureADMyOrg' }
$description = if ($MultitenantPublisher) {
    'multitenant publisher app for work or school accounts in any Entra directory, with Windows and browser redirects'
} else { "single-tenant desktop app with $SignInMethod sign-in" }
$name = 'Timeline Downloader'
$graph = '00000003-0000-0000-c000-000000000000'
# Microsoft Graph delegated ThreatHunting.Read.All. Optional detail permissions
# require a separate review in Entra. Keep the initial request read-only.
$hunting = 'b152eca8-ea73-4a48-8c98-1a6742673d99'

function Invoke-TimelineAzure([string[]]$Arguments) {
    $result = & az @Arguments --only-show-errors --output json
    if ($LASTEXITCODE -ne 0) { throw 'Azure CLI did not complete the requested step. Check the preceding error.' }
    if ($result) { return ,(ConvertFrom-Json -InputObject ($result -join [Environment]::NewLine) -NoEnumerate) }
}

function Assert-TimelineTenant {
    $context = Invoke-TimelineAzure @('account','show','--query','{tenant:tenantId,cloud:environmentName,type:user.type}')
    if ($context.cloud -ne 'AzureCloud' -or $context.type -ne 'user' -or $context.tenant -ne $TenantId.ToString()) {
        throw 'Sign in to Azure CLI interactively with the authorized work account in the specified public-cloud directory.'
    }
}

Assert-TimelineTenant
$matchesByName = Invoke-TimelineAzure @('ad','app','list','--filter',"displayName eq '$name'",'--query','[].appId')
if ($matchesByName -isnot [array]) { throw 'Could not verify existing registrations. Check All applications in Entra.' }
if ($matchesByName.Count -gt 0) {
    throw 'An app with this name already exists. Verify the approved client ID with IT. No existing app was modified.'
}
Write-Output "Directory $TenantId. Proposed new $description for $name."
Write-Output 'Requests delegated Microsoft Graph ThreatHunting.Read.All. An authorized administrator reviews consent separately.'
if (!$Create) {
    Write-Output 'Read-only check finished. Confirm with IT that no approved registration exists under another name.'
    return
}
if (!$PSCmdlet.ShouldProcess($TenantId.ToString(), "Create $name as a $description and add its home enterprise application")) { return }

$permissions = @(
    @{ resourceAppId=$graph; resourceAccess=@(@{ id=$hunting; type='Scope' }) }
)
$manifest = [IO.Path]::GetTempFileName()
$client = ''
try {
    [IO.File]::WriteAllText($manifest, (ConvertTo-Json -InputObject $permissions -Depth 5))
    Assert-TimelineTenant
    $created = Invoke-TimelineAzure @('ad','app','create','--display-name',$name,'--sign-in-audience',$audience,
        '--required-resource-accesses',"@$manifest",'--query','appId')
    if ($created -isnot [string] -or $created -notmatch '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$' -or
        [guid]$created -eq [guid]::Empty -or $created -eq $graph -or $created -eq $TenantId.ToString()) {
        throw 'Missing or invalid new application ID.'
    }
    $client = $created.ToLowerInvariant()
    $redirects = @()
    if ($MultitenantPublisher -or $SignInMethod -eq 'Windows') { $redirects += "ms-appx-web://Microsoft.AAD.BrokerPlugin/$client" }
    if ($MultitenantPublisher -or $SignInMethod -eq 'Browser') { $redirects += 'http://localhost' }
    # Only the ID returned by this creation may be updated. Never edit by name.
    Assert-TimelineTenant
    $null = Invoke-TimelineAzure (@('ad','app','update','--id',$client,'--public-client-redirect-uris') + $redirects)
    Assert-TimelineTenant
    $app = Invoke-TimelineAzure @('ad','app','show','--id',$client,'--query',
        '{id:appId,audience:signInAudience,redirects:publicClient.redirectUris,permissions:requiredResourceAccess}')
    if ($app.id -ne $client -or $app.audience -cne $audience -or @($app.redirects).Count -ne $redirects.Count -or
        (Compare-Object $redirects @($app.redirects) -CaseSensitive) -or
        @($app.permissions).Count -ne 1 -or $app.permissions[0].resourceAppId -ne $graph -or
        @($app.permissions[0].resourceAccess).Count -ne 1 -or $app.permissions[0].resourceAccess[0].id -ne $hunting -or
        $app.permissions[0].resourceAccess[0].type -cne 'Scope') {
        throw 'The registered redirect, audience or requested permission could not be verified.'
    }
    Assert-TimelineTenant
    $principal = Invoke-TimelineAzure @('ad','sp','create','--id',$client,'--query','appId')
    if ($principal -ne $client) { throw 'Could not confirm the new enterprise application.' }
} catch {
    $where = if ($client) { "client $client" } else { "the app named $name" }
    throw "Registration may be incomplete. Review $where in Entra before retrying. Nothing was deleted. $($_.Exception.Message)"
} finally {
    Remove-Item -LiteralPath $manifest -ErrorAction Stop
}

if ($MultitenantPublisher) {
    Write-Output 'Organization-only multitenant app and both redirects verified. Review publisher verification and test in a second authorized directory before release.'
    Write-Output 'Each customer must review consent in its own directory. No customer consent was granted.'
    Write-Output "PublisherClientId = $client"
    return
}
Write-Output "Redirect verified for $SignInMethod sign-in. Admin consent is still required in Entra under API permissions."
Write-Output 'After approval, share only the following two lines internally. Paste both into either ID field.'
Write-Output "Directory (tenant) ID = $TenantId"
Write-Output "Application (client) ID = $client"
