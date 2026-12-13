[Timeline Downloader](../README.md) / Administrator guide

# Approve a read-only pilot

The public preview connects to the Microsoft public cloud using the signed-in analyst's work account. It ships without a tenant or application ID. An approved desktop registration, delegated consent and the analyst's own data access are separate prerequisites.

## Request for IT

Copy this message into your internal request system. Include the [preview release](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.4.0-preview.1) for review.

```text
Could you check whether our organization has approved Timeline Downloader
0.4.0 Preview 1 for a read-only pilot? I want to test Windows sign-in and
one day of Defender activity for an authorized test device.

Please confirm that our software policy permits the unsigned
Timeline-Downloader.exe and Timeline.SignIn.exe. Does the approved Entra
desktop registration have the Windows broker redirect and admin consent
for delegated Microsoft Graph ThreatHunting.Read.All?

If approved, please send the Directory (tenant) ID and Application (client)
ID through our internal channel. I also need read access to the selected
Defender table and test device.

For a separate 180-day test, do we already retain that table in a
queryable Sentinel or Log Analytics workspace? Please confirm the dates
available and any query costs. I am only requesting a check of our
existing retention, without enabling additional services.
```

## Who can resolve each requirement?

| Question | Where to check |
| --- | --- |
| May the test PC run both files? | Endpoint management or software approval team |
| Is this desktop client approved and consented? | Entra app owner and an administrator authorized to grant consent |
| Can this analyst see this table and device? | Defender administrator or security operations lead |
| Are older records queryable, and what might queries cost? | Sentinel or Log Analytics workspace owner |

An analyst who already meets these conditions can [test the existing configuration](VALIDATION.md) without an additional administrator action. Permission to create an app registration alone does not confer admin consent. Use only a registration approved for this software.

## Configure Windows sign-in

1. Review both files in the [release](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.4.0-preview.1). The preview includes an unsigned Windows x64 desktop application and a bundled, self-contained Microsoft Authentication Library (MSAL) component. Confirm endpoint policy permits both. Compare the downloaded executable with the [published SHA-256 digest](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.4.0-preview.1/SHA256SUMS.txt).

   ```powershell
   Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256
   ```

   A matching digest verifies the downloaded bytes against that reference. It does not establish publisher identity.

2. In the [Microsoft Entra admin center](https://entra.microsoft.com/), open **Entra ID → App registrations**. Select the approved registration or follow your organization's [registration process](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-register-app). For a single organization, choose a single-tenant public desktop client. On **Overview**, find **Directory (tenant) ID** and **Application (client) ID**. Do not use the object ID.

3. In **Authentication → Mobile and desktop applications**, configure the redirect for each method your organization approves.

   | Sign-in method | Redirect URI |
   | --- | --- |
   | [Windows Web Account Manager](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-acquire-token-wam) | `ms-appx-web://Microsoft.AAD.BrokerPlugin/{client_id}` |
   | Optional default browser | `http://localhost` |

   Replace `{client_id}`, including braces, with the Application ID. After entering the client ID, expand **Where do I find these IDs?** to copy the exact URI. Neither method requires private browsing.

4. Under **API permissions**, select **Microsoft Graph → Delegated permissions → ThreatHunting.Read.All**. An authorized administrator must [grant consent](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/grant-admin-consent) for this [permission](https://learn.microsoft.com/en-us/graph/permissions-reference#threathuntingreadall). Review all requested permissions before approval. [Verify the grant](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/manage-application-permissions) for the test user in the target tenant. No client secret, application-only permissions or write permissions are needed for this pilot.

5. Check any required app assignment, sign-in policy, licensing, [Defender advanced hunting access](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-overview), table permissions and device scope. Share the two public IDs internally. Keep normal multifactor authentication and Conditional Access policies in effect.

## Optional access

Enable these features only when they are part of the approved test. Start with the base Graph permission above.

| Feature | Additional requirements |
| --- | --- |
| Alert evidence | Access to the [AlertEvidence table](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-alertevidence-table) through hunting. No extra Graph scope for this option. |
| Graph alert details and linked incidents | Delegated [SecurityAlert.Read.All](https://learn.microsoft.com/en-us/graph/api/security-alert-get?view=graph-rest-1.0) and [SecurityIncident.Read.All](https://learn.microsoft.com/en-us/graph/api/security-incident-get?view=graph-rest-1.0) with admin consent and appropriate user roles. Reconnect with the option enabled. |
| Connected primary Sentinel analytics | The selected data must be available to the analyst through [Graph hunting](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0). **Automatic** uses that existing context. |
| Specific Log Analytics workspace | Workspace ID, delegated Log Analytics API [Data.Read](https://learn.microsoft.com/en-us/azure/azure-monitor/logs/api/access-api), appropriate consent and read access to the workspace and tables. Check costs before using **Check sources**. |
| Sentinel data lake | Experimental. Requires an existing workspace name and ID, suitable query permissions and consent for the [Sentinel data lake query service](https://learn.microsoft.com/en-us/azure/sentinel/datalake/kql-queries-api). Validate delegated access and schemas in the target tenant. |

## What runs on the workstation?

Use an interactive x64 session on Windows 11 or Windows 10 (version 1809 or later). The app extracts its bundled `Timeline.SignIn.exe` under `%LOCALAPPDATA%\Timeline Downloader\SignIn\<SHA-256>` on first use and checks the copy against the embedded file. No separate .NET runtime installation is needed.

In Windows mode, the component asks Windows to sign the user in, makes the selected Microsoft requests and returns account identity, directory ID, query results and status to the desktop app. The interface never needs a password, session cookie or token. A workspace may require an additional Microsoft prompt for the same account.

**Disconnect** ends the app connection. Existing Windows and browser sign-ins remain under Microsoft control. Optional saved IDs and display settings use local WebView2 storage. Clear saved IDs in **Display & privacy**. See [case storage and exports](REFERENCE.md#file-formats-and-data-handling) before using organizational data.

[Run the validation checklist](VALIDATION.md) · [Return to collection instructions](../README.md#connect-to-microsoft-defender)
