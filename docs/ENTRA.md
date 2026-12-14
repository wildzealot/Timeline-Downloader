[Timeline Downloader](../README.md) / Microsoft Entra setup

# Connect Timeline Downloader to your organization

**The application is Timeline Downloader.** Your work account signs in through this desktop app. It reads Defender XDR Advanced Hunting through Microsoft Graph. You choose the devices or users to investigate after sign-in.

Your organization can use one approved desktop registration for its analysts. Each person signs in separately and needs their own access to the requested data. Installing software, approving its connection and assigning Defender access are separate steps.

## Choose your path

If Readiness shows **Built in**, choose **New collection → Continue with Windows**. Missing approval opens **Ask IT for access** for supported Microsoft errors. An authorized administrator can use **Set up my organization** to [review and add the shared app](PUBLISHER.md#customer-administrators).

The steps below apply to organizations using their own registration. To build that edition, run `./scripts/Build.ps1 -OrganizationSetup` from the repository root. See [build requirements](REFERENCE.md#build-and-release).

| What you have | Where to go |
| --- | --- |
| Two public IDs from IT | **New collection → I have the two IDs** |
| No IDs or unsure of approval | **New collection → Ask IT for access → Copy request for IT** |
| Authority to manage Entra applications | **New collection → Register Timeline Downloader** or [automated setup](#automated-setup-for-administrators) |
| An organization-managed installation | Confirm the account and continue. IT supplies the registration. |

If you see the ID fields immediately, use **Setup options and IT help** to return to the choices. In **0.6.0 Preview 1**, the guided screen is unavailable. Use the [request for IT](ADMIN.md#request-for-it) and enter the two IDs separately.

### For analysts

1. Check that your organization allows the program and its Windows sign-in helper. If you need approval, select your sign-in method in **Ask IT for access**. Leave optional alert details off for the first test.
2. Review and copy the request to your internal support channel. The app sends nothing. Ask IT to confirm which sign-in method is approved.
3. Open **I have the two IDs**. Paste the two labeled lines supplied by IT into either field or enter each value individually. Compare both IDs with the approved registration. Keep passwords, cookies, tokens and client secrets out of the app. A correct format alone cannot prove approval.
4. Select **Continue with Windows** or use the approved browser option. The app remembers the two IDs after successful sign-in if you leave that option enabled. Use **Display & privacy → Forget saved IDs** to clear them.
5. Select one authorized device and **Last 24 hours**. For a full device timeline, keep all seven device tables and **Include alert evidence** selected. A single-table access test will omit the other tables. Select **Check sources** and review the result before starting a collection. See [troubleshooting](#troubleshooting) if blocked.

## Automated setup for administrators

**Scope** — An optional [PowerShell helper](../scripts/Register-EntraApp.ps1) prepares one new single-tenant public desktop app in the Microsoft public cloud. Start by confirming whether IT already has a registration for this product under any name. Reuse that registration if approved.

The helper is separate from the analyst application. It uses the [Azure CLI app commands](https://learn.microsoft.com/en-us/cli/azure/ad/app) and [enterprise application creation](https://learn.microsoft.com/en-us/cli/azure/ad/sp#az-ad-sp-create). It creates no password, certificate, access grant, role assignment or Azure resource. The desktop app never runs this script or receives administrator privileges.

### 1. Check the directory

Use an authorized work account, PowerShell 7.4 or later and a current [Azure CLI](https://learn.microsoft.com/en-us/cli/azure/install-azure-cli) on an approved administration workstation. Obtain and review the script from this repository. Run the following from the repository root. Use the **Tenant ID** from Entra ID → Overview. Complete the [Microsoft sign-in prompt](https://learn.microsoft.com/en-us/cli/azure/authenticate-azure-cli-interactively) yourself.

```powershell
$tenant = Read-Host 'Directory (tenant) ID'
az login --tenant $tenant --allow-no-subscriptions --output none
./scripts/Register-EntraApp.ps1 -TenantId $tenant
```

The default check reads the current account context and looks for a registration named **Timeline Downloader**. A name match is a reason to review the existing app with its owner. A name search cannot establish who owns a registration or find a differently named one. If directory access is unavailable, ask the Entra app owner for help.

### 2. Create once, only if needed

If a new registration is approved, review the proposed action before confirming.

```powershell
./scripts/Register-EntraApp.ps1 -TenantId $tenant -Create -WhatIf
./scripts/Register-EntraApp.ps1 -TenantId $tenant -Create
```

Windows sign-in is the default. For an approved browser-only registration, add `-SignInMethod Browser` to both commands. Choose the method before creating the app. Do not run creation twice for two methods. Review additional redirects on the existing registration in Entra.

The helper checks the active directory, requests only delegated `ThreatHunting.Read.All`, configures the selected redirect on the new application ID, reads the configuration back and creates its [local enterprise application](https://learn.microsoft.com/en-us/entra/identity-platform/app-objects-and-service-principals). It stops on a mismatch. If interrupted after creation, review the reported ID in Entra and finish missing steps manually. It never deletes a registration or updates an existing one by name.

**Continue to [consent and handoff](#consent-and-handoff).** A successful setup command confirms configuration only. The helper has been tested with simulated Azure CLI responses. Validate it in an approved pilot directory before operational use.

## Portal setup for administrators

1. Open [Microsoft Entra](https://entra.microsoft.com/) and verify the directory. Under **Entra ID → App registrations → All applications**, check the approved client ID and owner with IT.
2. If a new application is needed, select **New registration**, name it **Timeline Downloader**, choose accounts in this organizational directory only and select **Register**. See [Microsoft's registration procedure](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-register-app).
3. Copy **Directory (tenant) ID** and **Application (client) ID** from **Overview**. Skip **Object ID**. In the desktop setup guide, enter the two IDs and choose **Configure access**.
4. In Entra, open **Authentication → Add a platform → Mobile and desktop applications**. Use **Copy redirect URI** for the selected sign-in method and save. The [Windows broker redirect](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-acquire-token-wam) contains the actual client ID. The approved browser alternative uses `http://localhost`.
5. Open **API permissions → Add a permission → Microsoft Graph → Delegated permissions**. Choose `ThreatHunting.Read.All` and add it. For optional alert and incident details, separately review `SecurityAlert.Read.All` and `SecurityIncident.Read.All`. The baseline workflow uses delegated read access. No client secret is needed.

## Consent and handoff

1. An authorized administrator should review **every permission** on the registration, including any pre-existing ones. Follow your organization's [admin consent process](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/grant-admin-consent) and confirm the grant for [ThreatHunting.Read.All](https://learn.microsoft.com/en-us/graph/permissions-reference#threathuntingreadall).
2. Check user assignment, licenses, Defender hunting rights and device scope. Test with an approved analyst. A successful Microsoft sign-in alone cannot establish data access.
3. Use **Copy both IDs** or copy the last two lines from the completed helper. Send them internally after approval along with the approved sign-in method. The analyst can paste the two lines together. The following illustrates the labels only.

```text
Directory (tenant) ID = <directory GUID>
Application (client) ID = <desktop client GUID>
```

## Troubleshooting

| What you see | What to check |
| --- | --- |
| The registration is missing or the name is unfamiliar | Ask the app owner to confirm the directory and approved client ID. Avoid creating a second app. |
| Microsoft reports a redirect mismatch | Compare the selected sign-in method with the saved desktop redirect for this client. |
| An administrator must approve the app | Have the authorized administrator review the requested delegated permissions and user assignment. |
| Sign-in succeeds but a source is denied | Check Defender roles, table permissions and scope for the signed-in user. |
| No rows in the selected interval | Compare the same device, table and UTC times in Defender. Review retention and available sources. |
| A saved case will not reconnect | Use its original work account, registration and sign-in method. |

[Five read-only checks](CHECK-ACCESS.md) · [Administrator guide](ADMIN.md) · [Live validation](VALIDATION.md) · [Privacy](PRIVACY.md)
