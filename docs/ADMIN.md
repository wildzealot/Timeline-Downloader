[Timeline Downloader](../README.md) / Administrator guide

# Approve a read-only pilot

For a build with a **Built in** registration, use [customer administrator consent](PUBLISHER.md#customer-administrators). Confirm the publisher client ID against your approved release. No customer-owned registration is required for this option.

See [one-time Entra setup](ENTRA.md) for the guided portal steps, optional administrator-run PowerShell helper and analyst instructions. The helper checks the current tenant and searches for an existing registration by default. Registration creation requires explicit approval. Consent remains a separate administrative decision.

The app connects to the Microsoft public cloud using the signed-in analyst's work account. Preview 1 ships without a tenant or application ID. Current standard builds embed the shared public application ID. An approved desktop registration, delegated consent and the analyst's own data access are separate prerequisites.

## Request for IT

Copy this message into your internal request system. Include the [preview release](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.6.0-preview.3) for review.

```text
Could you check whether our organization has approved Timeline Downloader
0.6.0 Preview 3 for a read-only pilot? I want to test Windows sign-in and
one day of Defender activity for an authorized test device.

Please confirm the approved deployment path for the desktop app and
sign-in helper. If signing is required, can the packaging team provide a
signed, managed installation?

Preview 3 includes a shared Entra application. Please verify its public
client ID against the approved release and check the publisher, delegated
Microsoft Graph ThreatHunting.Read.All consent and any user assignment.
An authorized administrator can use New collection → Set up my organization
on an approved PC to review the request. I also need access to the selected
Defender table and test device.

For a separate 180-day test, do we already retain that table in a
queryable source, such as an existing Defender stream, archive or
workspace? Please confirm the dates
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

1. Review both files in the [release](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.6.0-preview.3). The preview includes an unsigned Windows x64 desktop application and a bundled, self-contained Microsoft Authentication Library (MSAL) component. Confirm endpoint policy permits both. Compare the downloaded executable with the [published SHA-256 digest](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.6.0-preview.3/SHA256SUMS.txt).

   ```powershell
   Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256
   ```

   A matching digest verifies the downloaded bytes against that reference. It does not establish publisher identity.

   If **Readiness → Entra registration** shows **Built in**, follow [shared app approval](PUBLISHER.md#customer-administrators). Steps 2–5 below apply to organizations using their own registration.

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

## Build a signed managed installer

This is a private packaging workflow for the software deployment team. The public Windows download is unsigned. A managed MSIX requires a trusted code-signing certificate and an approved single-tenant desktop registration. Keep organization-specific artifacts in internal distribution. Signing grants no Microsoft API permissions.

1. Review the [build prerequisites](REFERENCE.md#build-and-release) and install the Windows SDK 10.0.19041 or later with x64 MakeAppx and SignTool. Use an isolated build checkout. Target Windows 11 or Windows 10 build 19041 or later on x64 with WebView2.
2. Select an unexpired, trusted code-signing certificate with its private key available in the build identity's Current User personal certificate store. Use the approved RFC 3161 timestamp service. Keep private keys out of the checkout, command line and CI logs.
3. From the repository root, use PowerShell 7.4 or later. The example reads only public identifiers and signing metadata from the build environment.

```powershell
$settings = @{
    Enterprise        = $true
    DirectoryId       = $env:TD_DIRECTORY_ID
    PublicClientId    = $env:TD_APPLICATION_ID
    SigningThumbprint = $env:TD_SIGNER_THUMBPRINT
    TimestampServer   = $env:TD_TIMESTAMP_URL
}
./scripts/Build.ps1 @settings
```

4. The build signs and timestamps the helper before embedding it, signs the desktop executable, creates an [MSIX package](https://learn.microsoft.com/en-us/windows/msix/desktop/desktop-to-uwp-manual-conversion) and [signs the installer](https://learn.microsoft.com/en-us/windows/msix/package/sign-app-package-using-signtool). It verifies each signature, rejects missing timestamps and checks the extracted payload against the staged files before copying the installer. Distribute only the newly verified MSIX and checksum in `release/enterprise/<version>`. Keep the build checkout private. Never publish its intermediate executables.
5. Use your approved distribution channel to test installation, launch, signature trust, packaged Windows sign-in and updates. **Readiness** should show **Managed**. The installation supplies the approved directory and application IDs. The desktop backend rejects different IDs. It loads only the adjacent helper matching its embedded copy. The client and directory IDs are public identifiers visible in the application.
6. Complete [tenant validation](VALIDATION.md) on a permitted test PC. Check the location and lifecycle of packaged app data before upgrades or removal. Preserve cases according to policy. Keep the package identity and publisher stable and increment the package version for upgrades.

**Validation scope.** After a portable build, `./scripts/Test-Enterprise.ps1` checks the registration lock, missing signing inputs and SDK packaging with disposable files. It also checks upgrade identity and version ordering, detects altered contents and verifies fresh extraction from a clean package. It never signs, installs or publishes a package. Successful deployment and live Microsoft access require separate validation with your organization's certificate, policy and tenant.

## Verify a managed installation or upgrade

Use an approved test PC and the same Windows profile throughout the test.

1. Record the approved MSIX hash, certificate thumbprint and four-part version internally. Verify the package signature and checksum before distribution. Use the organization's deployment channel.
2. After installation run the read-only check below in Windows PowerShell. The script checks the [current user's installed package](https://learn.microsoft.com/en-us/powershell/module/appx/get-appxpackage?view=windowsserver2025-ps), version, architecture and status. It checks both executable signatures, timestamps and publisher against the expected signer. Supply the approved MSIX and the SHA-256 digest from the trusted build record. The script verifies the package digest, then compares the installed desktop app and sign-in helper to the files inside it. It leaves the installation and cases untouched.
3. Launch the managed app. In the sample, add a bookmark and a note, then save a case to an approved location outside the package. Close and reopen it. Complete the [live sign-in checks](VALIDATION.md#verify-windows-sign-in) separately.
4. Before upgrading, stop Windows schedules using **Stop and keep case**. Preserve required cases outside the package and verify they reopen under the same profile. Close the app. Keep the package name, publisher, architecture and application ID stable. Increase the version.
5. Upgrade through the approved channel and repeat the checks using the new expected version. Verify the sample note and bookmark survived, then check sign-in and fresh coverage. Recreate approved schedules from the updated installation.
6. If verification fails, pause deployment. Preserve the cases. Use IT's tested repair or replacement package and repeat the checks. Do not assume that removing a package preserves application data or that another profile can decrypt an existing case.

```powershell
./scripts/Test-ManagedInstallation.ps1 `
    -ExpectedVersion 0.6.0.0 `
    -SigningThumbprint $env:TD_SIGNER_THUMBPRINT `
    -ApprovedPackage $env:TD_APPROVED_MSIX_PATH `
    -PackageSHA256 $env:TD_APPROVED_MSIX_SHA256
```

Set the three environment variables to the approved executable signer's certificate thumbprint, the local path to the approved installer and the independently recorded package digest. Use the version from that same record. Require **Matched** for both files. Omitting both package arguments runs the signature and version checks alone. **Not checked** means that the installed files still need to be compared with the approved build.

## Daily collection permissions

Scheduling is optional. Windows must allow this user to create a visible [interactive task](https://learn.microsoft.com/en-us/windows/win32/taskschd/security-contexts-for-running-tasks) and to run the selected executable at its installed path. The task uses the signed-in profile and the same approved delegated Microsoft access. There is no service account, saved password, private browser, tenant change or separate streaming destination. If policy blocks Task Scheduler or silent sign-in, use the open-case option. Verify packaging rules for app data and scheduled execution on a pilot PC before deployment.

## What runs on the workstation?

Use an interactive x64 session on Windows 11 or Windows 10 (version 1809 or later). The portable app extracts its bundled `Timeline.SignIn.exe` under `%LOCALAPPDATA%\Timeline Downloader\SignIn\<SHA-256>` on first use and checks the copy against the embedded file. No separate .NET runtime installation is needed.

In Windows mode, the component asks Windows to sign the user in, makes the selected Microsoft requests and returns account identity, directory ID, query results and status to the desktop app. The interface never needs a password, session cookie or token. A workspace may require an additional Microsoft prompt for the same account.

**Disconnect** ends the app connection and pauses Windows schedules associated with that Windows sign-in. Closing the app leaves Windows schedules in place. Existing Windows and browser sign-ins remain under Microsoft control. Optional saved IDs and display settings use local WebView2 storage. Clear saved IDs in **Display & privacy**. See [case storage and exports](REFERENCE.md#file-formats-and-data-handling) before using organizational data.

[Run the validation checklist](VALIDATION.md) · [Return to collection instructions](../README.md#connect-to-microsoft-defender)
