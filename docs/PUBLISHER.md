[Timeline Downloader](../README.md) / Microsoft Entra

# Sign in with a work account across organizations

**[Download 0.6.0 Preview 3 for Windows](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.6.0-preview.3)** · This unsigned pilot includes the shared application ID. Look for **Built in** under **Readiness → Entra registration**. Preview 1 uses the [organization-owned setup](ENTRA.md).

The publisher registered Timeline Downloader once. When an authorized administrator approves access in a customer directory, Microsoft creates the local enterprise application if needed. Your organization controls permissions and assignment. [How multitenant consent works](https://learn.microsoft.com/en-us/entra/identity-platform/howto-convert-app-to-be-multi-tenant).

## Analysts

1. Open **New collection → Continue with Windows**. Use a work account approved for Defender XDR. If Windows selects a different account, select **Choose a different work account**. You can also choose **Default browser**. Microsoft may require MFA or a compliant device.
2. If Microsoft offers **Request approval**, use your organization's request process. Otherwise choose **Ask IT for access → Copy request for IT** and submit the note to your help desk. Recognized missing-consent errors open the guide automatically. No one needs your password, codes or case data.
3. After approval, choose **Try sign-in again** or reopen **New collection**. Confirm the analyst account and organization. Leave optional alert details off for your first test.
4. Select an authorized test device, a table with recent activity and **Last 24 hours**. Use **Check sources**. A successful sign-in alone cannot confirm hunting access.

![First connection, with actions for analysts and administrators](images/shared-connection.png)

The app supports organizational accounts in the Microsoft public cloud. For work as a guest or in another directory, verify which organization Microsoft selected. Use your organization's designated installation if you need a specific tenant.

## Customer administrators

| Verify before approval | Expected for the project pilot |
| --- | --- |
| Application name | Timeline Downloader |
| Public Application (client) ID | `0847683c-36fc-43e6-8da9-9f1fc168e801` |
| Sign-in audience | Microsoft Entra work or school accounts |
| Microsoft publisher verification | Unverified at the time of the pilot. Follow your organization's publisher and software approval policies. |
| Default Graph permission | Delegated [ThreatHunting.Read.All](https://learn.microsoft.com/en-us/graph/permissions-reference#threathuntingreadall) |

1. Use an independently approved copy of the app on your own administrative workstation. Select **New collection**. Leave **Include Graph alert details and linked incidents** off unless those extra permissions are approved for review. This option adds delegated `SecurityAlert.Read.All` and `SecurityIncident.Read.All` to the request.
2. Select **Set up my organization**. Compare the ID above with your approved build and verify every requested permission. A name match alone is insufficient. Stop if you cannot verify the application.
3. If authorized, confirm your role and select **Review in Microsoft**. This opens [Microsoft's organization-wide consent screen](https://learn.microsoft.com/en-us/entra/identity-platform/v2-admin-consent) in your default browser. Microsoft determines your authority. Use an account from the intended home organization. Confirm the directory, publisher and permissions before deciding. If you administer another directory as a guest, use the [tenant-specific Entra procedure](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/grant-admin-consent) instead.
4. Return to the app. The browser response ends the review. It cannot establish a connection or prove access. **Stop waiting** closes the local listener without reversing an Entra decision. If the window expires, check the existing decision before retrying.
5. In **Entra ID → Enterprise applications → All applications**, confirm the application ID and **Security → Permissions**. Review **Users and groups** if assignment is required. Follow your organization's Conditional Access rules. Analysts still need Defender licensing, hunting permissions and access to the intended devices and tables. Have an analyst independently test **Check sources**.

![Review permissions and app identity before opening Microsoft](images/organization-review.png)

**Using your own approval process?** Review [pending admin consent requests](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/review-admin-consent-requests) or use [Microsoft's tenant-wide consent procedure](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/grant-admin-consent) with the independently verified public client ID. Your organization can restrict assignment or withdraw consent. For the [private registration option](ENTRA.md), follow your organization's instructions.

**Validation status** · Microsoft returned the expected audience, redirects, home enterprise app and delegated permission for the publisher registration. The UI and approval return paths have been tested with simulations. Actual customer approval, analyst authentication and cross-tenant collection require an authorized [live pilot](VALIDATION.md).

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
2. The [standard build](REFERENCE.md#build-and-release) includes the project's public **Application (client) ID** and uses the `organizations` authority. The publisher directory ID is unnecessary for the build. The [Microsoft Store identity file](STORE.md) is a different input. If you maintain your own distribution, supply your own reviewed registration as follows.

```powershell
$client = Read-Host 'Approved multitenant Application (client) ID'
./scripts/Build.ps1 -StoreRehearsal -PublisherClientId $client
./scripts/Test-Store.ps1
```

For the final Store upload, use `./scripts/Build.ps1 -StoreIdentity ./store-identity.local.json -PublisherClientId $client`. Compare the public client ID in the verification report with the approved registration. A local desktop test build uses `./scripts/Build.ps1 -PublisherClientId $client`. For the original organization-owned wizard use `./scripts/Build.ps1 -OrganizationSetup`. Managed packages keep their own locked registration.

3. Before distribution, run the [live checks](VALIDATION.md) in two authorized directories. Verify pre-consent denial, consent, Windows and browser sign-in, user assignment, optional permissions, case ownership, scheduled updates and revocation. Never use a synthetic client ID for a live pilot. Record evidence with sensitive values removed.
4. Keep the original registration and build available for existing cases. Saved investigations and schedules are bound to the original directory, application and account. Changing the registration does not transfer that identity. New collections can use the shared app. Historical coverage is unchanged.
