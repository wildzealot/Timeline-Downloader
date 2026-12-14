[Timeline Downloader](../README.md) / Microsoft Entra

# Sign in with a work account across organizations

**Status** — This repository supports a publisher-owned multitenant registration. The build and sign-in screens have been tested with a synthetic client ID and simulated responses. There is no published production client ID or verified cross-tenant pilot yet. The public 0.6.0 Preview 1 still needs an [organization-owned registration](ENTRA.md).

A publisher registers Timeline Downloader once in its own Microsoft Entra workforce directory. Each customer reviews the app and approves delegated access in its own directory. Microsoft records a local enterprise application there. This avoids a separate app registration for each customer. See [how multitenant consent works](https://learn.microsoft.com/en-us/entra/identity-platform/howto-convert-app-to-be-multi-tenant).

## Analysts

1. Confirm your organization approves the software and its publisher. Open **Readiness → Entra registration**. **Built in** means this build includes the public client ID. It says nothing about your organization's consent.
2. Select **New collection → Continue with Windows**. If Windows selects the wrong account, select **Choose a different work account**. Use **Default browser** if approved. Microsoft may require MFA or a compliant device.
3. If you need approval, expand **Need administrator approval?** and copy the request into your internal support system. Keep optional alert details off for the first test.
4. Select a permitted test device, a table with recent activity and **Last 24 hours**. Use **Check sources** to verify access before collection.

The shared app accepts organizational accounts in the Microsoft public cloud. It uses the directory Microsoft resolves during sign-in. For a guest or cross-directory investigation, verify the actual organization before collecting. Use your organization's designated installation if you need a specific tenant configuration.

## Customer administrators

1. Obtain the **Application (client) ID** and publisher details from an independently approved release. Compare them with the application shown in Entra and the value under **Need administrator approval?**. Never approve on display name alone. Until a production identity is published, use an approved pilot identity or the [organization-owned option](ENTRA.md).
2. If the application already exists under **Entra ID → Enterprise applications → All applications**, open **Security → Permissions**. For a pending request, use [Admin consent requests → My Pending](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/review-admin-consent-requests). If the enterprise app has yet to be provisioned, an authorized administrator can follow Microsoft's [tenant-wide consent procedure](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/grant-admin-consent#construct-the-url-for-granting-tenant-wide-admin-consent) with the verified publisher client ID and the customer's verified directory. Use the intended customer tenant and review all permissions.
3. The baseline is delegated Microsoft Graph [ThreatHunting.Read.All](https://learn.microsoft.com/en-us/graph/permissions-reference#threathuntingreadall). Optional Graph alert and incident details need separate review of `SecurityAlert.Read.All` and `SecurityIncident.Read.All`. Adding permissions can require another approval. The desktop app requests no application-only access.
4. Apply your normal app assignment and Conditional Access rules. Consider restricting assignment to the analyst group. Confirm Defender licensing, hunting permissions, table access and device scope for each analyst. Test consent and denial with accounts authorized for the pilot.

Each organization controls its grant. Your Entra administrator can review or withdraw access locally. The publisher receives no customer credentials or investigation data from the desktop app. Historical availability continues to depend on the customer's data sources and retention.

## Publisher setup

### 1. Choose a home directory

Use a workforce tenant that the project is authorized to operate for the lifetime of the app. Do not use an employer's production directory without explicit authorization to own a public application there.

If you need a directory, follow [Microsoft's tenant setup guide](https://learn.microsoft.com/en-us/entra/fundamentals/create-new-tenant). Microsoft limits creating additional workforce tenants in the admin center to eligible paid customers and links to new-account options. Review billing and identity requirements before enrolling. Store developer registration by itself does not supply the Entra application.

Use a work or school identity in the publisher directory. Assign app ownership and recovery responsibility. Plan [publisher verification](https://learn.microsoft.com/en-us/entra/identity-platform/publisher-verification-overview) before recruiting outside tenants. Microsoft requires a verified Microsoft AI Cloud Partner Program global account, an appropriate Partner ID and a qualifying publisher domain for that badge. Some customers restrict unverified apps. Store code signing and Entra publisher verification are separate.

### 2. Register once

Choose one of these procedures. Keep any existing customer registrations unchanged.

**Portal**

1. Open [Microsoft Entra](https://entra.microsoft.com/) in the publisher directory. Go to **Entra ID → App registrations**. Check for an approved existing registration. Otherwise select **New registration** and name it **Timeline Downloader**.
2. Select **Accounts in any organizational directory**. This corresponds to `AzureADMultipleOrgs`. Select **Register** and copy the public **Application (client) ID** from **Overview**.
3. Under **Authentication → Add a platform → Mobile and desktop applications**, configure the [Windows broker](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-acquire-token-wam) redirect `ms-appx-web://Microsoft.AAD.BrokerPlugin/{client_id}`, replacing the placeholder with the actual client ID, and the [system browser](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-app-registration) redirect `http://localhost`.
4. Configure **API permissions → Microsoft Graph → Delegated permissions → ThreatHunting.Read.All**. Review any default permissions and retain only the ones needed. Document and separately review any optional permissions. A public desktop client requires no embedded secret or certificate.

**Administrator automation**

Review [Register-EntraApp.ps1](../scripts/Register-EntraApp.ps1). Use PowerShell 7.4 or newer with the [Azure CLI](https://learn.microsoft.com/en-us/cli/azure/authenticate-azure-cli-interactively). Sign in to the authorized publisher directory on the administration workstation. Run from the repository root.

```powershell
$home = Read-Host 'Authorized publisher directory ID'
az login --tenant $home --allow-no-subscriptions --output none
./scripts/Register-EntraApp.ps1 -TenantId $home -MultitenantPublisher
./scripts/Register-EntraApp.ps1 -TenantId $home -MultitenantPublisher -Create -WhatIf
```

These checks do not create anything. If a new shared application is approved, run the creation step and review the confirmation.

```powershell
./scripts/Register-EntraApp.ps1 -TenantId $home -MultitenantPublisher -Create
```

The explicit publisher option selects work or school accounts across directories. The command requests only the baseline delegated permission, configures both redirects on the new app, verifies them and creates its home enterprise application. No customer registration or grant is created. A name match stops the command. For an incomplete run, inspect Entra before retrying. Without the publisher option, the helper defaults to a single-tenant registration.

### 3. Review, package and pilot

1. Confirm audience, permissions, ownership, redirects, publisher domain, support links and [privacy policy](PRIVACY.md) in Entra. Publish the approved public client ID and publisher name in the release notes after review. Keep administrator credentials and internal tenant settings out of builds.
2. Supply the public **Application (client) ID** to the [build](REFERENCE.md#build-and-release). The app uses the `organizations` authority. The publisher directory ID is unnecessary for the build. The [Microsoft Store identity file](STORE.md) is a different input.

```powershell
$client = Read-Host 'Approved multitenant Application (client) ID'
./scripts/Build.ps1 -StoreRehearsal -PublisherClientId $client
./scripts/Test-Store.ps1
```

For the final Store upload, use `./scripts/Build.ps1 -StoreIdentity ./store-identity.local.json -PublisherClientId $client`. Compare the public client ID in the verification report with the approved registration. A local desktop test build uses `./scripts/Build.ps1 -PublisherClientId $client`. Without this flag, the original guided and managed build paths remain available.

3. Before distribution, run the [live checks](VALIDATION.md) in two authorized directories. Verify pre-consent denial, consent, Windows and browser sign-in, user assignment, optional permissions, case ownership, scheduled updates and revocation. Never use a synthetic client ID for a live pilot. Record evidence with sensitive values removed.
4. Keep the original registration and build available for existing cases. Saved investigations and schedules are bound to the original directory, application and account. Changing the registration does not transfer that identity. New collections can use the shared app. Historical coverage is unchanged.
