[Timeline Downloader](../README.md) / Reference

# Collection and file reference

[Targets](#targets) · [Event details](#event-details) · [Scheduled tasks](#scheduled-task-details) · [Coverage](#what-coverage-means) · [Recovery](#recovery-and-future-history) · [File formats](#file-formats-and-data-handling) · [Build](#build-and-release)

## Targets

Enter up to 100 devices and accounts in total, separated by commas or new lines. Use a full DNS name or device ID when a short name could match more than one domain. For users, a sign-in name is also called a user principal name (UPN). Choose a subset in **Activity tables** to limit the collection.

| Target | Lookup and coverage |
| --- | --- |
| Devices | Full DNS name, short host name or 40-character Defender device ID. Short names can match multiple domains. Queries DeviceProcessEvents, DeviceNetworkEvents, DeviceFileEvents, DeviceLogonEvents, DeviceRegistryEvents, DeviceImageLoadEvents and DeviceEvents. |
| Users | User principal name or Entra object ID. Queries IdentityLogonEvents, IdentityDirectoryEvents, IdentityQueryEvents, EntraIdSignInEvents and CloudAppEvents. Cloud event AccountId values can use a different identifier. Use object IDs when available. |

## Alerts and incidents

**Include alert evidence** queries the [AlertEvidence table](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-alertevidence-table) for the specified devices and users with the same hunting permission. The alert count is by ID. The timeline includes individual evidence rows. The scope can miss an alert that only references an unrelated entity or an identifier outside the filter.

For additional context, enable **Include Graph alert details and linked incidents** before sign-in. This requires delegated [SecurityAlert.Read.All](https://learn.microsoft.com/en-us/graph/api/security-alert-get?view=graph-rest-1.0) and [SecurityIncident.Read.All](https://learn.microsoft.com/en-us/graph/api/security-incident-get?view=graph-rest-1.0) and suitable roles. The app requests matching alerts and follows their incident IDs. A response can include other affected entities. Missing details are flagged. Provider guidance is displayed for review. The app does not change alert or incident state.

A red diamond on the timeline marks alert evidence. The **By incident** view groups alerts with an incident ID in the source. **Surrounding activity** shows 15 minutes on either side of the selected time across devices. Time proximity alone does not establish a relationship.

**Entities → Processes** shows up to 1,000 matches at a time. Use search to narrow the results. The app verifies parent links against the full case. Both records must be visible for the tree to indent a child under its parent.

## Event details

Select a row in **Timeline**. **Overview** groups the recorded facts. **Fields** searches names, source paths and values in the selected record, including supported JSON inside `AdditionalFields` and `EventData`. **Raw JSON** shows the original event. The viewer works locally on the current case. It needs no additional Microsoft permissions.

### Try the sample

1. Select the newest `msedge.exe` event on WKSTN-042. Compare its command line with its parent's command line. **View parent event #2179** opens the matching PowerShell process. **Back to event** restores the original selection and filters.
2. Press **Ctrl+F** and search for `PowerShell command`. The command and the initiating process command line describe different evidence. A script filename in either field cannot establish the content of a file.
3. Search for `PowerShell script block` and select either part. Expand the text to read both parts together. The source record numbers follow the recorded sequence. In **Fields**, search for `ScriptBlockText` to check the selected part on its own.
4. Search for `ViewMode` to see the previous and current registry data. Try `report.pdf` for a file event or `login.microsoftonline.com` for network endpoints, ports and protocol.

### What the evidence supports

| Evidence | What to check |
| --- | --- |
| Processes | [Defender process events](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-deviceprocessevents-table) can include the parent, its parent, command lines, accounts and creation times. In a file or network event, the initiating process is the actor. The viewer also recognizes imported [Windows 4688](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4688) and [Sysmon process creation](https://learn.microsoft.com/en-us/sysinternals/downloads/sysmon) records with identifying fields. |
| Parent links | The viewer requires exactly one process creation with a matching stable ID on the same device, using device ID when available or the full recorded name otherwise. Both timestamps are required. A later process or conflicting PID or image prevents a link. A PID alone is insufficient. |
| PowerShell | Include **DeviceProcessEvents** and **DeviceEvents** when collecting device activity. Available fields vary. A script block appears only when its text is present in the case. The viewer also recognizes structured [PowerShell event 4104](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_logging_windows) records in supported imports. It does not read a device's Windows logs directly. |
| Split scripts | The viewer combines numbered parts for the same device and script block ID only with one record per part and consistent metadata. It limits assembly to 512 parts and 2 MiB of combined text. Missing, repeated, conflicting or oversized parts leave a warning and the available fragment. A combined block represents those parts only. |
| Files, registry and network | Look for previous names or paths, file hashes and origin, previous and current registry data, URLs, addresses and ports. **Record SHA-256** identifies the saved event data. File and process hashes appear under their own headings. |
| Sign-ins and alerts | Check accounts, logon type, status, remote addresses and failure information. For alert evidence, check the alert and incident IDs, severity and evidence role. |

Commands and scripts are displayed as plain text. **Copy** copies the recorded text to the clipboard. Treat it as sensitive and avoid pasting it into a shell. No script or command is run by the viewer.

## Scheduled task details

Open **Timeline**, press **Ctrl+F** and search for `scheduled task`. You can also search for a task name, executable path or script filename. For live collection, include the device and **DeviceEvents** in your selection. The app reads fields already present in the event, including [Defender’s AdditionalFields](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-deviceevents-table). Reopening an older encrypted case rebuilds the display from its original records.

1. In the sample, select **\\Contoso\\Inventory report**. The row previews the program and script filename. **Overview** shows the full executable path, arguments with their original quoting, working directory and run-as account when present. Multiple actions appear in definition order.
2. Select the **FIN-024** event at **23:18:56 UTC**. Its description is **Daily sync** and its initiating process is `explorer.exe`. Neither field identifies the scheduled program. The viewer marks the missing task name and action explicitly.
3. Use **Raw JSON** to check the source fields. **Copy details** copies labeled plain text. The viewer never runs commands or opens script files. Arguments can contain sensitive data.

When available, the viewer reads task XML from `TaskContent` and prefers `TaskContentNew` for updates. These fields also appear in Windows security events [4698](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4698) and [4702](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4702) imported as JSONL or CSV. If the definition is unreadable or exceeds the 1 MiB text limit, check the original record. A task creation or update describes its configuration. Confirm execution separately with process activity on the same device. A script path alone cannot establish the contents of the script.

## History sources

[Choose a history source](../README.md#request-up-to-180-days) based on data already available in your tenant. See [optional access](ADMIN.md#optional-access) for permissions. The [published Defender for Endpoint APIs](https://learn.microsoft.com/en-us/defender-endpoint/api/exposed-apis-list) do not document an exact equivalent to the full portal timeline download.

| History source | What the app requests |
| --- | --- |
| Automatic | Graph hunting and the connected primary analytics context. The review checks the requested portions of the last 30 days, days 31–90 and days 91–180 separately. An empty response cannot prove workspace connectivity. |
| Log Analytics workspace | Graph until the chosen boundary, then the [Azure Monitor Logs query API](https://learn.microsoft.com/en-us/azure/azure-monitor/logs/api/access-api) for the older interval in one existing workspace. Requires the workspace GUID, delegated Log Analytics Data.Read and workspace read access. |
| Sentinel data lake (experimental) | Graph until the chosen boundary, then the [Sentinel data lake KQL API](https://learn.microsoft.com/en-us/azure/sentinel/datalake/kql-queries-api) for older retained records. Requires workspace name, GUID, suitable query access and consent for the query service. The app requests delegated sign-in for the [documented query service audience](https://techcommunity.microsoft.com/blog/microsoftsentinelblog/running-kql-queries-on-microsoft-sentinel-data-lake-using-api/4503128). Delegated availability and table schemas need tenant validation. |

The [Graph hunting API](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0) can fall back to the caller's primary workspace when a requested workspace is inaccessible. For this reason, the explicit Log Analytics option queries that workspace directly. Workspace requests may incur Azure charges, including the source check. The app uses an existing configuration and can prompt for the same Microsoft account again. It expects the selected event tables to exist with matching identity columns and TimeGenerated in the explicit workspace. A failed scope check is shown separately from zero matches. Raw data in cold archives or Azure Storage blobs is not automatically rehydrated.

[History without Sentinel](HISTORY.md) explains the difference between portal retention, matching events, and a previously configured streaming destination.

## What coverage means

**Coverage → Events by category** counts all loaded records, including undated rows and exact repeats. The activity chart counts dated records. The category buttons above the chart count events matching the other filters, including undated rows when no time range is applied. Select a count in Coverage to clear the other filters and open that category.

Imported records can identify a category directly in a recognized `Category` column or name a Defender table in fields such as `$table`, `TableName` or `Source`. For unlabelled records, the app examines the action. A filename such as `DeviceNetworkEvents.csv.gz` can help if the action is ambiguous. A recognized alert ID takes precedence. An Alert row from a spreadsheet without an alert ID is visible in the timeline but cannot link to an incident by itself.

Opening a saved case rebuilds these counts from the original stored rows. A case cannot restore events left out of an earlier export or skipped during the initial import. Reimport the original files to include newly available rows. **Prepare full device collection** reads the imported device names across all pages, removes repeated names and suggests a UTC window covering the observed minutes. Verify short hostnames and adjust dates before choosing **Check sources**. If there are more than 100 devices or an invalid name, use **New collection** to choose the intended targets. The resulting collection has its own coverage and does not merge live records into the import.

The desktop edition uses the [Microsoft Graph v1.0 hunting API](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0). Each table is queried separately in UTC windows of up to seven days, with an inclusive start and exclusive end. The app checks service counts, subdivides busy windows, retries transient failures and reports gaps. A failed or canceled replacement leaves the previous workspace available. Partially successful runs open with a coverage report.

**Observed history by table** groups the successful intervals, reports the earliest matching event in UTC and measures its age at the end of the requested range. Expand a table during review to see individual count queries. Coverage groups the actual download windows, so the number of intervals may change. Failed checks are excluded only for the exact reviewed selection on the same connection. An account mismatch stops the operation. Retry rechecks gaps. Empty periods still get a download-time count check.

A **Custom range** or **Choose number of days** request can span up to 180 days. An explicit workspace handoff can be set to 1–179 days. Without a workspace, the app uses Graph.

**Rolling history.** Graph can reject a period during review, download, retry or comparison as older records expire. If Graph explicitly rejects the dates, the app checks one-minute counts within the same table, targets and dates. It checks the newest minute first. If both ends can be queried, it tries shorter intervals. If only the newer end succeeds, it narrows the boundary to within one minute and retries the newer interval. Anything still unresolved stays visible, including the uncertain minute. There are at most eight subdivisions per original interval. Only the final, separate intervals contribute to totals.

### Recovering from a Microsoft Graph rate limit

Starting with 0.8.0, new collections use review counts to give smaller Graph tables an early turn. Requests rotate through the selected tables and alternate old and recent windows. After a rate limit, requests slow down and then speed up gradually after successful responses. Collection follows [Microsoft Graph's retry interval](https://learn.microsoft.com/en-us/graph/throttling#best-practices-to-handle-throttling). Without a usable retry time, the initial delay is 30 seconds and later delays double up to 64 minutes.

A long wait on an approved collection is saved to the [recovery queue](RECOVERY.md). Older builds and interactive count comparisons have a per-operation limit of seven retries per hunting request and 65 minutes of rate-limit waits. Check **Coverage → Observed history by table**. Failed or unqueried intervals have unknown counts. A successful empty interval returned zero matches. An unmatched account in an incomplete case can still have activity.

For an existing collection, reopen the encrypted case or the latest snapshot in **Investigations**. In **Coverage**, choose **Connect and retry gaps** or **Retry gaps**. This reuses the original request and skips successfully collected intervals. Verify that the incomplete interval count reaches zero, then check each table. A table denial still allows other tables to be checked. An expired session requires reconnecting. None of these conditions triggers an automatic change to the requested date range.

**Collection completeness** runs automatically for each live collection and increment. Open **Coverage** to see the checked range, automatic repairs and any [Graph recovery passes](RECOVERY.md#how-multiple-passes-work). **Compare again** runs a separate read-only comparison across the saved case. Older cases may show **Compare with source**. It groups counts by table and UTC day, including partial days at source and query boundaries. New queries can incur workspace costs. [Reconnect to the case](#reconnecting-to-a-case) and resolve gaps before comparing. Save the case to retain the comparison. An extension replaces it with a new result for the approved increment.

A count match checks the response for that request. It cannot establish that every event available in the portal was returned. Visibility, licensing, delayed ingestion, account aliases and retention affect the results. Portal-only events can differ from the supported APIs. The app never reads or replays portal sessions.

For older or different portal activity, import authorized [Defender device timeline CSV exports](https://learn.microsoft.com/en-us/defender-xdr/entity-page-device) or existing JSONL files. Keep the source files for reference.

A query from `09:00` to `10:00` UTC includes an event at `09:00`. An event at exactly `10:00` belongs in the next window. The two intervals can be joined without counting a boundary event twice. **Display & privacy** can show local time on the timeline. Collection, filter input, comparison boundaries and reports use UTC.

## Reconnecting to a case

Reopen your encrypted case on the original PC under the same Windows profile. You can read and annotate saved events offline. For a live update, retry or comparison, use the same Microsoft work account, directory, app registration and sign-in method used to collect the case.

**Investigations** and **Coverage** explain a sign-in mismatch before a new query starts.

1. In **Investigations**, select **Disconnect** if a different account is active. Disconnecting also pauses Windows schedules for that account.
2. Select **Connect Microsoft**. When the case records its original method, the app selects **Windows sign-in** or **Default browser** for you. If Windows selects the wrong account, check **Choose a different work account**. Use the approved original registration.
3. Return to **Investigations** to resume, retry or extend the case. For count comparisons, open **Coverage**. If the warning persists, use **Copy request for IT** to get a message without account or case details. Nothing is sent automatically.

Older cases without an account reference still require the original directory. The app cannot verify who collected them or attach a new owner on retry. To set up a Windows schedule, collect a new case with Windows sign-in. Browser cases can update while the app is open.

## Recovery and future history

Live runs save encrypted snapshots in `%LOCALAPPDATA%\Timeline Downloader\Collections`. Starting with 0.8.0, an approved request is saved before its first collection query. Each verified interval has an encrypted checkpoint. If the app closes unexpectedly, reconnect with the original account to recover from the last saved interval. Choose **Investigations → Recovery queue** to pause or resume. In 0.8.3 the open timeline updates after a recovery pass when the owner, scope and earlier records match. Edits stay in the active view. Save them before switching cases. For older snapshots without a recovery entry, **Retry gaps** reuses the saved request and skips verified subranges.

**Collect new activity** extends a completed live case from its last exclusive end to the current time. It preserves prior records, notes and searches. Run it before the source expires.

For a completed, recent case, use **Investigations → Collect new activity daily while this case is open**. The app schedules an update every 24 hours, leaves the most recent 30 minutes for ingestion and maintains an encrypted local snapshot. Later daily updates in the same session can replace this rolling snapshot. Use **Save case** to preserve a specific point in time. Closing the app, switching cases, signing out or encountering a failed update stops the schedule. Re-enable it when you reopen the case. If the last collection ended over 28 days ago, update manually first. Very late arrivals may require a new overlapping query. Monitor storage and delete old snapshots according to your organization's retention policy.

**Daily schedules** can continue after the application closes. Follow the [setup steps](HISTORY.md#let-windows-update-a-separate-copy). The visible Windows task is named `Timeline Downloader` followed by a generated identifier. It runs the same executable as the signed-in user. It passes only a mode and identifier. Encrypted settings and a separate encrypted case live in the snapshot folder. A schedule is tied to the original Windows profile, Microsoft account, tenant, application, case scope and executable location. Browser sign-in and older cases without that identity binding are ineligible.

A scheduled run checks for new Graph activity from the last successful end time until 30 minutes before the run. The task requests catch-up after missed runs. It can update only while the user is signed in to Windows. Schedules created in 0.8.0 or later check every 15 minutes for eligible retries. Unfinished work stays separate from the last verified case. Required prompts, access failures or gaps over 28 days can still require review. Reconnect and check the missing dates before scheduling a replacement.

If Windows saves an update just before an interruption, the next scheduled run can recover the last successful date and added event count from the encrypted copy. It checks the account, targets and next interval before continuing. If the case has changed unexpectedly, check the paused schedule and review the saved case.

There is no always-on service. For continuous future retention independent of this PC, a tenant administrator can separately configure [Defender streaming](https://learn.microsoft.com/en-us/defender-xdr/streaming-api) or Sentinel retention. Review access, coverage and costs first. The desktop app makes no tenant configuration changes.

## File formats and data handling

| Format | Use |
| --- | --- |
| JSONL and JSONL.gz | One event object per line. Preserves original field values, including large numeric IDs. Export reorders records by the current sort and compacts JSON. Session bookmarks and source labels stay separate. |
| CSV and TSV import | UTF-8 or BOM-marked UTF-16 with a header. Supports common English Defender headings. A CSV row becomes a JSON object with string values. NDJSON and gzip-compressed inputs are also accepted. |
| CSV export | Spreadsheet summary with category, source and bookmark status. Values may be shortened. Text that could be evaluated as a formula is prefixed with an apostrophe. |
| Coverage JSON | Scope, UTC bounds in epoch milliseconds, category and source counts, observed times, record ID ranges, missing targets and errors. Categories absent from `CategoryCounts` have zero records. |
| Investigation (.tdcase) | AES-256-GCM authenticated frames with a random file key protected by [Windows DPAPI](https://learn.microsoft.com/en-us/windows/win32/api/dpapi/nf-dpapi-cryptprotectdata). Use the original Windows account and PC. Losing the Windows key can make a case unrecoverable. |
| Evidence ZIP | Manifest, exact ingested JSON record strings and SHA-256 values, separate annotations, provider details, assessment, chronology and file checksums. In `manifest.json`, `ApplicationVersion` identifies the exporting app starting with 0.8.2. The existing `Version` field remains the compatibility identifier for the evidence format. Hash the UTF-8 value of Raw after decoding the JSON line. File hashes in the manifest cover original successful input files, including gzip bytes. Workspace and CSV records are reconstructed JSON. Original input files are not embedded. |

The app keeps readable overlapping records, including possible duplicates. Timestamps without offsets are interpreted as UTC. Numeric slash dates use US month/day order. Rows with recognized activity or entity fields but no readable time remain visible outside time filters and are excluded from the chart. Invalid JSON lines and mismatched CSV rows are counted. A broken archive, structural CSV error or JSON line over 32 MiB can exclude the whole file.

The working SQLite index is in memory. Large collections and reopening a case while another is loaded may require substantial RAM. Limit targets and tables on constrained machines. Use a protected workstation and storage. Only investigations and local recovery copies use application encryption. HTML, ZIP, coverage, CSV, JSONL and clipboard output can expose sensitive data. Retain original files independently. Checksums identify changes against a trusted reference and do not attest to Microsoft provenance.

Exact repeated JSON records are flagged by SHA-256. **Filters → Hide exact duplicates** keeps the first copy for viewing. All copies remain in the investigation and evidence package. Semantically equal records with different formatting can have different hashes. Local import makes no Microsoft requests. Optional remembered IDs and display preferences use WebView2 local storage. Use **Display & privacy** to clear saved IDs. Windows and browser sessions can remain active after the app disconnects.

## Build and release

A standard Windows or Store build now includes the [shared Entra registration](PUBLISHER.md). The app uses the `organizations` authority, identifies the directory at sign-in and ignores saved registration IDs. Analysts do not have to enter either ID. A maintainer can supply another authorized public client with `-PublisherClientId`. Forks should provide their own approved client or use `-OrganizationSetup`. Shared sign-in cannot be combined with private registration flags, managed installation or the legacy staged signing path.

On Windows x64 with Go 1.26, Node.js 24, .NET 10 SDK 10.0.405 or a newer patch in the same feature band, and PowerShell 7.4 or newer, run this command in the repository root.

```powershell
pwsh -File ./scripts/Build.ps1
```

The script restores locked dependencies and builds a self-contained Windows sign-in component. It checks the native library and fixed service routes offline, builds the React interface, runs Go tests and static checks, and embeds both components in a Wails executable. End users need no separate .NET installation. The `release` directory contains the executable, ZIP, notices, quick start and checksums. To compare a downloaded file with the published SHA-256 digest, use `Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256`.

For the [organization-owned setup wizard](ENTRA.md) run `./scripts/Build.ps1 -OrganizationSetup`. Portable builds can supply editable defaults using `-PublicClientId` and `-DirectoryId` with the organization's approved public identifiers. For a registered, consented [multitenant application](https://learn.microsoft.com/en-us/entra/identity-platform/howto-convert-app-to-be-multi-tenant), the directory may be `organizations`. The app binds each session to the directory Microsoft returns. Build defaults are visible in the executable. Never supply secrets.

Optional signing uses `-SigningThumbprint` and `-TimestampServer` with a trusted current-user Windows code signing certificate. The script signs the Windows component and the main executable and checks signatures and timestamps before packaging. The public release is unsigned.

The [managed build](ADMIN.md#build-a-signed-managed-installer) locks tenant and client IDs, requires signing and packages both executables together. Windows SDK validation checks the package layout and the payload hashes without installing a package.

Use the [Microsoft Store build guide](STORE.md) for a public MSIX. The Store workflow can rehearse the build without an account. Only a maintainer with the reserved identity can prepare the final upload. The **Windows release build** workflow creates unsigned test artifacts and can create an unsigned draft. The [SignPath workflow](SIGNING.md) is inactive. See the [code signing policy](CODE_SIGNING.md).

### Publish a tested Windows update

For each completed, tested update, release the matching source and portable Windows package together. While publisher verification is pending, the official GitHub download remains unsigned. Use a new version for each release and preserve existing tags and files.

1. Update the app version, user guide, download links and quick start. Run the standard public build above and the [applicable validation checks](VALIDATION.md). Test the actual package before publishing it.
2. Add `docs/releases/vX.Y.Z.md` with the changes, upgrade instructions, signing status and scope of testing. Copy both lines of the tested `release/SHA256SUMS.txt` into a fenced code block. Keep local evidence and customer information out of the repository.
3. Check the files with `./scripts/Publish-Windows.ps1`. Review the changes and commit the release on `main`.
4. For an authorized public release, run `./scripts/Publish-Windows.ps1 -Publish`. This pushes the committed source, uploads only the EXE, ZIP and checksum file to a draft, verifies their digests and checks that the branch still points to the intended commit. It then publishes the draft as Latest and checks the public tag and assets.
5. Download the public files and compare their hashes with the tested files. If publication is interrupted, inspect the existing draft, tag and release before retrying.

[Back to the user guide](../README.md) · [Administrator guide](ADMIN.md) · [Live validation](VALIDATION.md)
