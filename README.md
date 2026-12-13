# Timeline Downloader

Collect Microsoft Defender XDR activity and investigate device and identity timelines in one Windows app. Try it offline with 2,184 synthetic events, import your own exports, or connect to your organization with Windows single sign-on.

**[Download the Windows x64 preview](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.3.0-preview.1/Timeline-Downloader.exe)** · [ZIP with quick start](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.3.0-preview.1/Timeline-Downloader-windows-x64.zip) · [SHA-256 checksums](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.3.0-preview.1/SHA256SUMS.txt) · [Releases](https://github.com/wildzealot/Timeline-Downloader/releases)

This preview is unsigned. Windows sign-in requires an interactive Windows 10 (1809 or later) or Windows 11 x64 session. It requires the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Follow your organization's software policies. The offline workflow works without a Microsoft account. Microsoft Graph, Log Analytics and Sentinel data lake requests were tested with simulated responses. Live tenant verification is pending. See the [live validation checklist](docs/VALIDATION.md). The data lake connector is experimental.

![Timeline Downloader showing the activity chart, event list and detail panel with synthetic data](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.3.0-preview.1/Timeline-Downloader-preview.png)

## Start investigating

1. Run **Timeline-Downloader.exe**. The sample is labeled and isolated from real activity.
2. Choose **Import files** to open related exports together, or **New collection** for live data.
3. Check **Coverage** for failed windows, missed targets, skipped records and events without dates. Save the report if you need an audit trail.
4. Select a bar to zoom or a category to filter. Press **Ctrl+F** to search raw records. Select a row, move with the arrow keys, and compare **Overview** with **Raw JSON**. Click the page number to jump.
5. Bookmark events and select the bookmark beside **Filters** to view your shortlist. **Export** saves every matching row across all pages or the entire timeline.
6. Choose **Add note** to annotate the selected record and **Save view** to remember a search. Use **Save case** to keep your changes in an encrypted investigation. Return to **Investigations** to open it.
7. Select a red diamond for alert evidence in that interval. **Alerts & incidents** groups alerts by an incident ID supplied by the source. **Surrounding activity** opens 15 minutes on either side across all devices. This is temporal context only.
8. **Entities** shows device and account associations, files, network destinations and processes. The tree links records only when a parent unique process ID resolves unambiguously on the same device in the displayed results. The list shows up to 1,000 matches at a time. Search to narrow it. **Compare** splits dated activity at a chosen UTC time and links counts to their records.
9. In **Reports**, record an assessment and export a printable executive summary, technical chronology or evidence ZIP. Reports cover the entire investigation. Filters apply to event exports.
10. Open **Display & privacy** for compact event rows, dark appearance, local time and saved registration IDs. Collection, filter input, comparison boundaries and report times use UTC.

## Connect to Microsoft Defender

For authorized work or school accounts in the Microsoft public cloud, ask your administrator for an approved Microsoft Entra desktop app registration. [Microsoft's desktop app guide](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-desktop-app-sign-in) and [Graph hunting API documentation](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0) cover the prerequisites.

1. Use an approved single-tenant app registration. In **Authentication → Mobile and desktop applications**, register the [Windows Web Account Manager redirect](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-acquire-token-wam) `ms-appx-web://Microsoft.AAD.BrokerPlugin/{client_id}`. Replace the placeholder, including braces, with the Application ID. For the optional **Default browser** mode, register `http://localhost` separately.
2. Grant admin consent for the Microsoft Graph **delegated** permission `ThreatHunting.Read.All`. The signed-in user also needs Defender advanced hunting access. Check the applicable roles, licenses and table permissions.
3. In **New collection**, enter the **Directory (tenant) ID** and **Application (client) ID** from the registration Overview. These are public identifiers. The ID help section shows the exact redirect to share with IT. Never enter passwords, client secrets, cookies or tokens into Timeline Downloader.
4. Select **Continue with Windows**. The app tries your Windows work account first. Microsoft may prompt for an account, consent or multifactor authentication. Select **Choose a different work account** before signing in to open the account picker. Neither mode needs private browsing.
5. Enter up to 100 targets separated by commas or new lines. Choose a UTC range, history source and tables. **Check sources** retrieves counts and first and last observed dates. Review unavailable sources and retention limitations before selecting **Start collection**.
6. In **Help & about**, choose **Disconnect** to end the app connection. Windows and browser sign-ins remain under Microsoft control.

Windows sign-in runs a bundled Microsoft Authentication Library (MSAL) component. On first use the app extracts `Timeline.SignIn.exe` under `%LOCALAPPDATA%\Timeline Downloader\SignIn\<SHA-256>` and verifies the copy against the bundled file. Your organization's endpoint policy must permit both executables. The component handles Microsoft requests in a separate process. It sends the app your sign-in name, directory ID, query results and status information. Microsoft manages the sign-in session.

[View the Windows sign-in form](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.3.0-preview.1/Windows-sign-in.png)

| Target | Lookup and coverage |
| --- | --- |
| Devices | Full DNS name, short host name or 40-character Defender device ID. Short names can match multiple domains. Queries DeviceProcessEvents, DeviceNetworkEvents, DeviceFileEvents, DeviceLogonEvents, DeviceRegistryEvents, DeviceImageLoadEvents and DeviceEvents. |
| Users | User principal name or Entra object ID. Queries IdentityLogonEvents, IdentityDirectoryEvents, IdentityQueryEvents, EntraIdSignInEvents and CloudAppEvents. Cloud event AccountId values can use a different identifier. Use object IDs when available. |

### Alerts and incidents

**Include alert evidence** queries the [AlertEvidence table](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-alertevidence-table) for the specified devices and users with the same hunting permission. The alert count is by ID. The timeline includes individual evidence rows. The scope can miss an alert that only references an unrelated entity or an identifier outside the filter.

For additional context, enable **Include Graph alert details and linked incidents** before sign-in. This requires delegated [SecurityAlert.Read.All](https://learn.microsoft.com/en-us/graph/api/security-alert-get?view=graph-rest-1.0) and [SecurityIncident.Read.All](https://learn.microsoft.com/en-us/graph/api/security-incident-get?view=graph-rest-1.0) and suitable roles. The app requests matching alerts and follows their incident IDs. A response can include other affected entities. Missing details are flagged. Provider guidance is displayed for review. The app does not change alert or incident state.

### Request up to 180 days

Choose **Last 180 days** to collect retained data directly, without exporting or importing files. [Defender portal visibility](https://learn.microsoft.com/en-us/defender-xdr/data-privacy) can extend to 180 days. [Advanced hunting](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-overview) usually covers 30 days, with up to 90 days for some eligible tables and tenants. The [published endpoint APIs](https://learn.microsoft.com/en-us/defender-endpoint/api/exposed-apis-list) do not document a full equivalent to the portal timeline download.

For older records, the selected tables must already have queryable history, such as data retained in a connected Microsoft Sentinel workspace. [Enabling extended retention](https://learn.microsoft.com/en-us/azure/sentinel/manage-table-tiers-retention-isoc) affects new data and cannot backfill expired events. With a specific workspace, keep **Start workspace history** at 30 days unless you have confirmed 90-day hunting coverage for each selected table.

**Check sources** shows activity in three periods for a 180-day request. Inspect each table and the earliest matching event. A zero count alone cannot distinguish a quiet device from data outside the tenant's retention period.

| History source | What the app requests |
| --- | --- |
| Automatic | Graph hunting and the connected primary analytics context. The review checks the requested portions of the last 30 days, days 31–90 and days 91–180 separately. An empty response cannot prove workspace connectivity. |
| Log Analytics workspace | Graph for the recent 30 days (optionally 90), then the [Azure Monitor Logs query API](https://learn.microsoft.com/en-us/azure/azure-monitor/logs/api/access-api) for the older interval in one existing workspace. Requires the workspace GUID, delegated Log Analytics Data.Read and workspace read access. |
| Sentinel data lake (experimental) | Graph for the recent 30 days (optionally 90), then the [Sentinel data lake KQL API](https://learn.microsoft.com/en-us/azure/sentinel/datalake/kql-queries-api) for older retained records. Requires workspace name, GUID, suitable query access and consent for the query service. The app requests delegated sign-in for the [documented query service audience](https://techcommunity.microsoft.com/blog/microsoftsentinelblog/running-kql-queries-on-microsoft-sentinel-data-lake-using-api/4503128). Delegated availability and table schemas need tenant validation. |

[View an example source check with unconfirmed older history](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.3.0-preview.1/History-review.png)

The [Graph hunting API](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0) can fall back to the caller's primary workspace when a requested workspace is inaccessible. For this reason, the explicit Log Analytics option queries that workspace directly. Workspace requests may incur Azure charges, including the source check. The app uses an existing configuration and can prompt for the same Microsoft account again. It expects the selected event tables to exist with matching identity columns and TimeGenerated in the explicit workspace. A failed scope check is shown separately from zero matches. Raw data in cold archives or Azure Storage blobs is not automatically rehydrated.

### What coverage means

The desktop edition uses the [Microsoft Graph v1.0 hunting API](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0). Each table is queried separately in UTC windows of up to seven days, with an inclusive start and exclusive end. The app checks service counts, subdivides busy windows, retries transient failures and reports gaps. A failed or canceled replacement leaves the previous workspace available. Partially successful runs open with a coverage report.

A count match checks the response for that request. It cannot establish that every event available in the portal was returned. Visibility, licensing, delayed ingestion, account aliases and retention affect the results. Portal-only events can differ from the supported APIs. The app never reads or replays portal sessions.

For older or different portal activity, import authorized [Defender device timeline CSV exports](https://learn.microsoft.com/en-us/defender-xdr/entity-page-device) or existing JSONL files. Keep the source files for reference.

### Recovery and future history

Live runs save encrypted snapshots in `%LOCALAPPDATA%\Timeline Downloader\Collections`. A checkpoint follows the first successful collection window, then later successful windows at intervals of at least 90 seconds and again at completion or pause. A crash can lose work since the last checkpoint. **Pause collection** keeps the previous active timeline in place. Open the latest snapshot in **Investigations**, connect to the same tenant and choose **Resume collection**. **Retry gaps** retries incomplete intervals. Verified subranges are skipped. Each resumed run creates a separate snapshot. Use the delete action to remove unneeded local snapshots.

**Collect new activity** extends a completed live case from its last exclusive end to the current time. It preserves prior records, notes and searches. Run it before the source expires.

For a completed, recent case, use **Investigations → Collect new activity daily while this case is open**. The app schedules an update every 24 hours, leaves the most recent 30 minutes for ingestion and saves an encrypted local snapshot. Closing the app, switching cases, signing out or encountering a failed update stops the schedule. Re-enable it when you reopen the case. If the last collection ended over 28 days ago, update manually first. Very late arrivals may require a new overlapping query. Monitor storage and delete old snapshots according to your organization's retention policy.

There is no unattended service. For continuous future retention independent of this PC, a tenant administrator can separately configure [Defender streaming](https://learn.microsoft.com/en-us/defender-xdr/streaming-api) or Sentinel retention. Review access, coverage and costs first. The desktop app makes no tenant configuration changes.

## File formats and data handling

| Format | Use |
| --- | --- |
| JSONL and JSONL.gz | One event object per line. Preserves original field values, including large numeric IDs. Export reorders records by the current sort and compacts JSON. Session bookmarks and source labels stay separate. |
| CSV and TSV import | UTF-8 or BOM-marked UTF-16 with a header. Supports common English Defender headings. A CSV row becomes a JSON object with string values. NDJSON and gzip-compressed inputs are also accepted. |
| CSV export | Spreadsheet summary with category, source and bookmark status. Values may be shortened. Text that could be evaluated as a formula is prefixed with an apostrophe. |
| Coverage JSON | Scope, UTC bounds in epoch milliseconds, source counts, observed times, record ID ranges, missing targets and errors. |
| Investigation (.tdcase) | AES-256-GCM authenticated frames with a random file key protected by [Windows DPAPI](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata). Use the original Windows account and PC. Losing the Windows key can make a case unrecoverable. |
| Evidence ZIP | Manifest, exact ingested JSON record strings and SHA-256 values, separate annotations, provider details, assessment, chronology and file checksums. Hash the UTF-8 value of Raw after decoding the JSON line. File hashes in the manifest cover original successful input files, including gzip bytes. Workspace and CSV records are reconstructed JSON. Original input files are not embedded. |

The app keeps readable overlapping records, including possible duplicates. Timestamps without offsets are interpreted as UTC. Numeric slash dates use US month/day order. Rows with recognized activity or entity fields but no readable time remain visible outside time filters and are excluded from the chart. Invalid JSON lines and mismatched CSV rows are counted. A broken archive, structural CSV error or JSON line over 32 MiB can exclude the whole file.

The working SQLite index is in memory. Large collections and reopening a case while another is loaded may require substantial RAM. Limit targets and tables on constrained machines. Use a protected workstation and storage. Only investigations and local recovery copies use application encryption. HTML, ZIP, coverage, CSV, JSONL and clipboard output can expose sensitive data. Retain original files independently. Checksums identify changes against a trusted reference and do not attest to Microsoft provenance.

Exact repeated JSON records are flagged by SHA-256. **Filters → Hide exact duplicates** keeps the first copy for viewing. All copies remain in the investigation and evidence package. Semantically equal records with different formatting can have different hashes. Local import makes no Microsoft requests. Optional remembered IDs and display preferences use WebView2 local storage. Use **Display & privacy** to clear saved IDs. Windows and browser sessions can remain active after the app disconnects.

## Build and release

On Windows x64 with Go 1.26, Node.js 24, .NET 10 SDK 10.0.405 or a newer patch in the same feature band, and PowerShell 7.4 or newer, run this command in the repository root.

```powershell
pwsh -File ./scripts/Build.ps1
```

The script restores locked dependencies and builds a self-contained Windows sign-in component. It checks the native library and fixed service routes offline, builds the React interface, runs Go tests and static checks, and embeds both components in a Wails executable. End users need no separate .NET installation. The `release` directory contains the executable, ZIP, notices, quick start and checksums. To compare a downloaded file with the published SHA-256 digest, use `Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256`.

The public preview has no embedded Microsoft client registration. Managed builds can pass `-PublicClientId` and `-DirectoryId` with the organization's approved public identifiers. For a registered, consented [multitenant application](https://learn.microsoft.com/en-us/entra/identity-platform/howto-convert-app-to-be-multi-tenant), the directory may be `organizations`. The app binds each session to the directory Microsoft returns. Build defaults are visible in the executable. Never supply secrets.

Optional signing uses `-SigningThumbprint` and `-TimestampServer` with a trusted current-user Windows code signing certificate. The script signs the Windows component and the main executable and checks signatures and timestamps before packaging. The public preview is unsigned.

The manual **Windows preview** workflow uploads build artifacts. Its optional release step creates a draft prerelease for review. It does not publish automatically.

## Credits

This desktop adaptation is based on [Matthieu Gras's Timeline Downloader](https://github.com/matthieugras/timeline-downloader/tree/3aaad38f15290690e9ea60a75456612c5d822b09) and [his article on Defender timelines](https://www.binaryanalys.is/posts/defender_timeline/). It adapts the Go time splitting and JSON Lines writer, replaces the CLI and authentication path, and reads existing device and identity JSONL exports. See the [MIT license](LICENSE) and [third-party notices](frontend/src/notices.txt). This is an independent project with no Microsoft affiliation.
