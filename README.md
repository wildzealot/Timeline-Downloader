# Timeline Downloader

Collect Microsoft Defender XDR activity and investigate device and identity timelines in one Windows app. Try it offline with 2,184 synthetic events, import your own exports, or connect to your organization with Microsoft sign-in.

**[Download the Windows x64 preview](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.1.0-preview.1/Timeline-Downloader.exe)** · [ZIP with quick start](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.1.0-preview.1/Timeline-Downloader-windows-x64.zip) · [SHA-256 checksums](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.1.0-preview.1/SHA256SUMS.txt) · [Releases](https://github.com/wildzealot/Timeline-Downloader/releases)

This preview is unsigned. It requires the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). Follow your organization's software policies. The offline workflow works without a Microsoft account. Live collection has been tested with simulated Graph responses and still needs a live tenant trial.

![Timeline Downloader showing the activity chart, event list and detail panel with synthetic data](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.1.0-preview.1/Timeline-Downloader-preview.png)

## Start investigating

1. Run **Timeline-Downloader.exe**. The sample is labeled and isolated from real activity.
2. Choose **Import files** to open related exports together, or **New collection** for live data.
3. Check **Coverage** for failed windows, missed targets, skipped records and events without dates. Save the report if you need an audit trail.
4. Select a bar to zoom or a category to filter. Press **Ctrl+F** to search raw records. Select a row, move with the arrow keys, and compare **Overview** with **Raw JSON**. Click the page number to jump.
5. Bookmark events and select the bookmark beside **Filters** to view your shortlist. **Export** saves every matching row across all pages or the entire timeline.

The workspace is temporary. Export what you need before closing the app or replacing the timeline. To combine a live run with older records, export the run as JSON Lines, then select it and your older files together in **Import files**.

## Connect to Microsoft Defender

For authorized work or school accounts in the Microsoft public cloud, ask your administrator for an approved Microsoft Entra desktop app registration. [Microsoft's desktop app guide](https://learn.microsoft.com/en-us/entra/identity-platform/quickstart-desktop-app-sign-in) and [Graph hunting API documentation](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0) cover the prerequisites.

1. Create or use a single-tenant registration. Add the **Mobile and desktop applications** platform with the system browser redirect URI `http://localhost`.
2. Grant admin consent for the Microsoft Graph **delegated** permission `ThreatHunting.Read.All`. The signed-in user also needs Defender advanced hunting access. Check the applicable roles, licenses and table permissions.
3. Copy the **Directory (tenant) ID** and **Application (client) ID** from the registration's Overview into **New collection**. These are public identifiers. Sign in through Microsoft in the system browser. The app does not accept passwords, client secrets, session cookies or pasted tokens.
4. Enter up to 100 targets, separated by commas or new lines. Choose the UTC range and review the included tables before selecting **Start collection**. In **Help & about**, choose **Disconnect** to discard the app's in-memory connection. Your browser sign-in stays independent.

| Target | Lookup and coverage |
| --- | --- |
| Devices | Full DNS name, short host name or 40-character Defender device ID. Short names can match multiple domains. Queries DeviceProcessEvents, DeviceNetworkEvents, DeviceFileEvents, DeviceLogonEvents, DeviceRegistryEvents, DeviceImageLoadEvents and DeviceEvents. |
| Users | User principal name or Entra object ID. Queries IdentityLogonEvents, IdentityDirectoryEvents, IdentityQueryEvents, EntraIdSignInEvents and CloudAppEvents. Cloud event AccountId values can use a different identifier. Use object IDs when available. |

### What coverage means

The desktop edition uses the [Microsoft Graph v1.0 hunting API](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0). Each table is queried separately in UTC windows of up to seven days, with an inclusive start and exclusive end. The app checks service counts, subdivides busy windows, retries transient failures and reports gaps. A failed or canceled replacement leaves the previous workspace available. Partially successful runs open with a coverage report.

[Defender hunting retention](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-overview) normally covers 30 days. Eligible tenants may have up to 90 days for supported data. This app limits live queries to the last 90 days. A count match checks the response for that request. It cannot establish that every event available in the portal was returned. Visibility, licensing, delayed ingestion, account aliases and retention affect the results. The app does not query arbitrary Sentinel workspaces or reproduce the private portal timeline endpoint.

For older or different portal activity, import authorized [Defender device timeline CSV exports](https://learn.microsoft.com/en-us/defender-xdr/entity-page-device) or existing JSONL files. Keep the source files for reference.

## File formats and data handling

| Format | Use |
| --- | --- |
| JSONL and JSONL.gz | One event object per line. Preserves original field values, including large numeric IDs. Export reorders records by the current sort and compacts JSON. Session bookmarks and source labels stay separate. |
| CSV and TSV import | UTF-8 or BOM-marked UTF-16 with a header. Supports common English Defender headings. A CSV row becomes a JSON object with string values. NDJSON and gzip-compressed inputs are also accepted. |
| CSV export | Spreadsheet summary with category, source and bookmark status. Values may be shortened. Text that could be evaluated as a formula is prefixed with an apostrophe. |
| Coverage JSON | Scope, UTC bounds in epoch milliseconds, per-file or per-window counts, missing targets and errors for the entire workspace. |

The app keeps readable overlapping records, including possible duplicates. Timestamps without offsets are interpreted as UTC. Numeric slash dates use US month/day order. Rows with recognized activity or entity fields but no readable time remain visible outside time filters and are excluded from the chart. Invalid JSON lines and mismatched CSV rows are counted. A broken archive, structural CSV error or JSON line over 32 MiB can exclude the whole file.

The temporary SQLite index can use local disk and has no additional application-level encryption. Use a protected workstation and approved storage. Event records, coverage reports and clipboard copies can contain sensitive data. Importing a file does not send it to Microsoft. Network use for live collection is limited to the Microsoft identity and Graph clients. The preview does not persist its credential cache across app sessions.

## Build and release

On Windows x64 with Go 1.26, Node.js 24 and PowerShell 7.4 or newer, run this command in the repository root.

```powershell
pwsh -File ./scripts/Build.ps1
```

The script restores pinned dependencies, builds the React interface, runs Go tests and static checks, and embeds the interface in a Wails executable. The `release` directory contains the executable, ZIP, notices, quick start and checksums. To compare a downloaded file with the published SHA-256 digest, use `Get-FileHash .\Timeline-Downloader.exe -Algorithm SHA256`.

The manual **Windows preview** workflow uploads build artifacts. Its optional release step creates a draft prerelease for review. It does not publish automatically.

## Credits

This desktop adaptation is based on [Matthieu Gras's Timeline Downloader](https://github.com/matthieugras/timeline-downloader/tree/3aaad38f15290690e9ea60a75456612c5d822b09) and [his article on Defender timelines](https://www.binaryanalys.is/posts/defender_timeline/). It adapts the Go time splitting and JSON Lines writer, replaces the CLI and authentication path, and reads existing device and identity JSONL exports. See the [MIT license](LICENSE) and [third-party notices](frontend/src/notices.txt). This is an independent project with no Microsoft affiliation.
