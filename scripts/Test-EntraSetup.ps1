# Exercise only a local Azure CLI fixture, even on hosts with a signed-in CLI.
# No Microsoft account, network, tenant, sign-in or directory change is used.
$ErrorActionPreference = 'Stop'
$entry = Join-Path $PSScriptRoot 'Register-EntraApp.ps1'
$directory = 'bbbb2222-2222-2222-2222-222222222222'
$application = 'aaaa1111-1111-1111-1111-111111111111'

function Invoke-RegistrationFixture([string]$Scenario, [string]$Method = 'Windows') {
    $multi = $Method -eq 'Publisher'
    $expectedAudience = if ($multi) { 'AzureADMultipleOrgs' } else { 'AzureADMyOrg' }
    $state = @{ Writes=@(); Checks=0; Uri=''; Manifest=''; Permissions=@() }
    $LASTEXITCODE = 0
    function Invoke-FixtureAzureCLI {
        $verb = $args[0..2] -join ' '
        $arg = { param($list, $key)
            $n = [array]::IndexOf($list, $key)
            if ($n -lt 0) { throw "Missing $key" }
            $list[$n + 1]
        }
        if ($args -contains '--password' -or $args -contains '--secret') { throw 'Unexpected CLI argument.' }
        switch ($verb) {
            'account show --query' {
                $state.Checks++
                $id = if ($Scenario -eq 'wrong' -or ($Scenario -eq 'switched' -and $state.Checks -ge 3)) { $application } else { $directory }
                return (@{tenant=$id;cloud='AzureCloud';type='user'} | ConvertTo-Json -Compress)
            }
            'ad app list' {
                if ((& $arg $args '--filter') -cne "displayName eq 'Timeline Downloader'") { throw 'Incorrect filter.' }
                if ($Scenario -eq 'lookup') { throw 'Simulated lookup failure.' }
                if ($Scenario -eq 'existing') { return '["existing-app"]' }
                return '[]'
            }
            'ad app create' {
                $state.Writes += 'create'
                if ((& $arg $args '--sign-in-audience') -cne $expectedAudience -or (& $arg $args '--display-name') -cne 'Timeline Downloader') {
                    throw 'Unexpected registration.'
                }
                $state.Manifest = (& $arg $args '--required-resource-accesses').TrimStart('@')
                $state.Permissions = Get-Content -Raw -LiteralPath $state.Manifest | ConvertFrom-Json -NoEnumerate
                $resource = $state.Permissions[0]
                if ($state.Permissions -isnot [array] -or $state.Permissions.Count -ne 1 -or
                    $resource.resourceAppId -ne '00000003-0000-0000-c000-000000000000' -or $resource.resourceAccess.Count -ne 1 -or
                    $resource.resourceAccess[0].type -cne 'Scope' -or $resource.resourceAccess[0].id -ne 'b152eca8-ea73-4a48-8c98-1a6742673d99') {
                    throw 'Wrong delegated permission.'
                }
                if ($Scenario -eq 'invalid') { return '"unexpected"' }
                return ($application | ConvertTo-Json)
            }
            'ad app update' {
                if ((& $arg $args '--id') -ne $application) { throw 'Wrong update target.' }
                $state.Writes += 'redirect'
                $first = [array]::IndexOf($args, '--public-client-redirect-uris') + 1
                $last = [array]::IndexOf($args, '--only-show-errors') - 1
                if ($first -lt 1 -or $last -lt $first) { throw 'Missing desktop redirects.' }
                $state.Uri = @($args[$first..$last])
                if ($Scenario -eq 'failed') { throw 'Simulated redirect failure.' }
                return
            }
            'ad app show' {
                if ((& $arg $args '--id') -ne $application) { throw 'Wrong check target.' }
                $uri = if ($Scenario -eq 'mismatch') { 'wrong' } else { $state.Uri }
                $actualAudience = if ($Scenario -eq 'personal') { 'AzureADandPersonalMicrosoftAccount' } else { $expectedAudience }
                if ($Scenario -eq 'extra') { $uri = @($uri) + 'https://example.invalid' }
                if ($Scenario -eq 'missing') { $uri = @($uri)[0] }
                return (@{id=$application;audience=$actualAudience;redirects=@($uri);permissions=$state.Permissions} | ConvertTo-Json -Depth 8 -Compress)
            }
            'ad sp create' {
                if ((& $arg $args '--id') -ne $application) { throw 'Wrong principal target.' }
                $state.Writes += 'principal'
                return ($application | ConvertTo-Json)
            }
            default { throw "Unexpected CLI operation $verb" }
        }
    }

    Set-Alias -Name az -Value Invoke-FixtureAzureCLI -Scope Local
    if ((Get-Command az).Definition -ne 'Invoke-FixtureAzureCLI') { throw 'Fixture unavailable.' }
    $options = @{ TenantId=$directory; SignInMethod=$Method; Confirm=$false; Create=($Scenario -ne 'check'); WhatIf=($Scenario -eq 'dry') }
    if ($multi) {
        $options.Remove('SignInMethod')
        $options.MultitenantPublisher = $true
        if ($Scenario -eq 'mixed') { $options.SignInMethod = 'Windows' }
    }
    $expected = @{
        wrong='Sign in to Azure CLI*'; existing='An app with this name*'; lookup='Simulated lookup failure*'
        invalid='*Missing or invalid new application ID*'; switched='*Sign in to Azure CLI*'
        mismatch='*could not be verified*'; failed='*Simulated redirect failure*'
        personal='*could not be verified*'; extra='*could not be verified*'; missing='*could not be verified*'
        mixed='The publisher registration supports*'
    }
    $failure = ''
    try { $output = @(& $entry @options) } catch { $failure = $_.Exception.Message }
    if ($expected.ContainsKey($Scenario)) {
        if (!$failure -or $failure -notlike $expected[$Scenario]) { throw "Expected rejection for $Scenario. Received $failure" }
    } elseif ($failure) { throw $failure }
    $wanted = switch ($Scenario) {
        'success' { 'create redirect principal' }
        'switched' { 'create' }
        'invalid' { 'create' }
        'failed' { 'create redirect' }
        'mismatch' { 'create redirect' }
        'personal' { 'create redirect' }
        'extra' { 'create redirect' }
        'missing' { 'create redirect' }
        default { '' }
    }
    if (($state.Writes -join ' ') -cne $wanted) { throw "Incorrect operations for $Scenario." }
    if ($state.Manifest -and (Test-Path -LiteralPath $state.Manifest)) { throw 'Temporary manifest left behind.' }
    if ($Scenario -eq 'success' -and $multi) {
        if ($state.Uri.Count -ne 2 -or $state.Uri[0] -cne "ms-appx-web://Microsoft.AAD.BrokerPlugin/$application" -or
            $state.Uri[1] -cne 'http://localhost' -or $output[-1] -cne "PublisherClientId = $application" -or
            ($output -match 'Directory \(tenant\) ID =')) { throw 'Unexpected multitenant configuration.' }
    } elseif ($Scenario -eq 'success') {
        $uri = if ($Method -eq 'Windows') { "ms-appx-web://Microsoft.AAD.BrokerPlugin/$application" } else { 'http://localhost' }
        if ($state.Uri.Count -ne 1 -or $state.Uri[0] -cne $uri -or $output[-2] -cne "Directory (tenant) ID = $directory" -or $output[-1] -cne "Application (client) ID = $application") {
            throw 'Unexpected setup handoff.'
        }
    }
    Write-Output "Offline Entra check passed for $Scenario ($Method)."
}

foreach ($scenario in 'check','dry','wrong','existing','lookup','invalid','switched','failed','mismatch','success') {
    Invoke-RegistrationFixture $scenario
}
Invoke-RegistrationFixture 'success' 'Browser'
foreach ($scenario in 'check','dry','wrong','existing','mixed','switched','personal','extra','missing','success') {
    Invoke-RegistrationFixture $scenario 'Publisher'
}
