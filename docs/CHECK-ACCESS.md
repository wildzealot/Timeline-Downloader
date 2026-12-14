[Timeline Downloader](../README.md) / Work account checks

# Check your work account before collecting

**Need the application ID?** If Readiness shows **Built in**, see [shared sign-in and approval](PUBLISHER.md). For an organization-owned registration, see [first-time setup](ENTRA.md) for help requesting or locating both IDs.

You can do these checks in a regular work browser with your existing permissions. You do not need to run Timeline Downloader to check the organization’s setup. Leave registrations, consent, policies and retention settings unchanged. If a page is hidden or blocked, record **unknown** and continue with the other checks.

**When can I test without an Entra administrator?** You need approval to run this build, an approved desktop app registration with existing admin consent and your own access to the intended Defender data. You can use an approved registration without being able to manage it. An existing workspace is relevant only for older data.

## 1. Verify Defender hunting access

1. Sign in to [Microsoft Defender](https://security.microsoft.com/) using your work account. Confirm the intended organization in the account menu.
2. Expand **Investigation & response → Hunting → Advanced hunting**. In some layouts **Hunting** appears directly in the left menu. Choose [Advanced mode](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-modes) to use the query editor.
3. In **Schema**, find [DeviceProcessEvents](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-deviceprocessevents-table). Use a test device you are authorized to investigate and know was active in the past day.
4. If your organization permits this query, set the time picker to the last 24 hours. Replace the example with that device’s exact full DNS name. Select **Run query**. This returns a count only.

   ```kusto
   DeviceProcessEvents
   | where Timestamp >= ago(24h)
   | where DeviceName =` "test-pc.example.org"
   | count
   ```

A positive count confirms visible activity for this device and table. Zero means the query ran but returned no matches. Check the name and known activity. If the table is missing or denied, record that separately. The Defender team can check licensing, table permissions and device scope. This test does not grant the desktop app access.

## 2. Check whether you can view app registrations

If **Readiness → Entra registration** shows **Built in**, skip the registration lookup. The publisher owns the registration. Your IT team can verify **Enterprise applications** in your directory. The next two checks cover organization-owned registrations.

1. Open [Microsoft Entra](https://entra.microsoft.com/) in the same work browser and verify the directory.
2. Open **Entra ID → App registrations**. Use the search bar to find the page if needed.
3. Look for **All applications**. The **Owned applications** tab can be empty even when approved registrations exist. Do not select **New registration**.

If you can open the list, you have some visibility. If you cannot, check whether your internal software catalog or app owner has already supplied approved instructions and both IDs. A hidden page alone says nothing about whether your account can use an approved application. [Microsoft’s registration overview](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-register-app) explains where the identifiers come from.

## 3. Confirm that the right app has consent

1. Look up the registration your organization approved for Timeline Downloader. Its display name may differ. Check the **Application (client) ID** against your internal record. A matching name alone is insufficient. Never substitute a different app’s client ID.
2. If visible, open **Overview**. Note the **Directory (tenant) ID** and **Application (client) ID** privately. The **Object ID** is a different value.
3. Under **Authentication → Mobile and desktop applications**, check for `ms-appx-web://Microsoft.AAD.BrokerPlugin/{client_id}`. The actual [Windows redirect](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-acquire-token-wam) ends in the client ID without braces. The optional default browser uses `http://localhost` and does not test Windows single sign-on.
4. Under **API permissions**, look for **Microsoft Graph → ThreatHunting.Read.All**, type **Delegated**, with a granted status for your organization. A listed request by itself does not establish consent. For an externally registered client, an authorized reviewer can also check **Entra ID → Enterprise apps → All applications → the approved app → Permissions → Admin consent**. [Reviewing grants](https://learn.microsoft.com/en-us/entra/identity/enterprise-apps/manage-application-permissions) may require an administrative role.

Microsoft requires [administrator consent for this delegated permission](https://learn.microsoft.com/en-us/graph/permissions-reference#threathuntingreadall). If the grant is missing, an authorized approver must act. If you cannot see the grant but have approved deployment instructions, follow those instructions. If Microsoft requests approval, stop there. The [IT request](ADMIN.md#request-for-it) explains the minimum pilot.

## 4. Check available history

**Without Sentinel**, start with the [Defender history checks](HISTORY.md#what-to-verify-in-defender). Check the range available for your selected table independently from the portal device timeline. A previous stream to Azure Storage may exist even if you have no workspace. Leave all settings unchanged.

**If a workspace is available**, check its queryable range.

1. In Defender, open **System → Settings → Microsoft Sentinel → Workspaces**. If available, identify the [connected primary workspace](https://learn.microsoft.com/en-us/azure/sentinel/microsoft-sentinel-onboard). Do not connect or change anything.
2. In the [Azure portal](https://portal.azure.com/), search for **Log Analytics workspaces**. Select the approved workspace if visible. **Overview** shows the workspace ID for the explicit connector. Keep it internal.
3. Open **Tables** and find the same table you checked in step 1. For an Analytics plan table, compare **Analytics retention** with **Total retention**. Record what you can see. If necessary, ask the workspace owner which dates are available for direct queries.
4. Confirm any workspace query costs before choosing **Check sources**. A workspace may exist without containing the selected table or target. Lack of visibility in your account leaves the answer unknown.

**When retention varies or there is no stream**, start with **Automatic · Microsoft Graph**. Choose **Check sources** to see what this account can query for each target and table. Repeat for other administrators using their own accounts. There is no organization-wide day count to enter. If a workspace is unavailable, skip workspace setup and review the [options without Sentinel](HISTORY.md).

**Example.** A table with 30 days of analytics retention and 180 days of total retention may hold older records in [long-term storage](https://learn.microsoft.com/en-us/azure/azure-monitor/logs/data-retention-configure?tabs=portal). That does not establish 180 days of direct query access. [Defender portal history and hunting access differ](https://learn.microsoft.com/en-us/defender-xdr/data-privacy). Compare known activity across all periods using the [live test checklist](VALIDATION.md#verify-180-days-without-file-transfers). You can still test recent activity separately.

## 5. Confirm Windows software approval

1. Check your internal software policy and approved application catalog. If your organization uses [Intune Company Portal](https://learn.microsoft.com/en-us/intune/intune-service/user-help/install-apps-cpapp-windows), open **Company Portal → Apps** and search for Timeline Downloader.
2. If signed software is required, ask for a [managed installer](ADMIN.md#build-a-signed-managed-installer). For the public download, confirm that approval covers this **unsigned preview**, including `Timeline-Downloader.exe` and the bundled `Timeline.SignIn.exe`. Approval for a managed version may be limited to that version.
3. If a download is authorized, compare its SHA-256 with the [release checksums](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.6.0-preview.3/SHA256SUMS.txt) using the [verification instructions](ADMIN.md#configure-windows-sign-in). Checking the file does not require launching it.
4. If policy is unclear or Windows blocks either file, ask endpoint support. Keep the controls enabled. A missing catalog entry alone does not prove a ban. A successful launch alone does not prove approval.

## Understand an access message

For a limited access test, leave optional Graph alert details off. Use **New collection → Windows sign-in → Last 24 hours**, select one known table and clear **Include alert evidence**. Choose **Check sources**. Confirm the test target and scope before collecting. This test omits every other table. For a full device timeline, keep all seven device tables and alert evidence selected.

![Simulated Windows sign-in approval message with required access, checks and a copyable IT request](images/access-guidance.png)

| Message | What it establishes | Next action |
| --- | --- | --- |
| Administrator approval required (`AADSTS90094`) | Microsoft requires an administrator’s grant. | Confirm the approved registration with its owner. |
| Redirect mismatch (`AADSTS50011`) | The return address does not match the registration. | Compare the chosen sign-in method with the URI shown in the ID help section. |
| Conditional Access (`AADSTS53003`) | A sign-in policy blocked this request. | Contact identity support and keep your normal security controls enabled. |
| HTTP 401 | The service did not accept this sign-in. | Reconnect with the original approved account and retry. |
| HTTP 403 | The named service denied access. The precise reason can be unknown. | Review the permission and user access shown for that action. |
| No matches | The query returned zero matching records. | Check the identifier, range, ingestion and retention. |

The app uses [documented Microsoft sign-in codes](https://learn.microsoft.com/en-us/entra/identity-platform/reference-error-codes) when available. **Copy request for IT** copies fixed guidance for the failed action and the recognized code. It excludes registration IDs, account names, devices, records and raw Microsoft error text. Nothing is sent automatically.

## Record your results

Keep identifiers private. This summary is sufficient to decide the next step. Choose one result per line.

```text
1. Defender table check     positive count / zero / denied / unknown
2. App registrations       visible / limited / hidden
3. Approved app            confirmed / needs approval / unknown
4. Workspace history       queryable through day ___ / not used / hidden / unknown
5. Windows approval        approved / blocked / unknown
```

[Start a one-day test](VALIDATION.md#verify-windows-sign-in) · [Request help from IT](ADMIN.md#request-for-it) · [Return to README](../README.md)
