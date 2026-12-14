# Timeline Downloader

Build a timeline of Microsoft Defender XDR activity on Windows. Follow a device or account from an alert to the surrounding events, inspect the original records and save an investigation you can reopen.

## Downloads and code signing policy

**New in 0.8.4** · Timeline Downloader makes multiple passes when Microsoft Graph limits requests. It records the affected tables and times, retries missing work automatically and runs a mandatory final count check. Open **Coverage** to follow progress or review the outcome. [How recovery works](docs/RECOVERY.md)

**Testing on a work laptop?** [Follow the 0.8.4 checklist](docs/pilot/README.md) to check the download, confirm all seven event categories and save a short report locally. You can also record a launch block. Use only approved software and sample data.

[All releases](https://github.com/wildzealot/Timeline-Downloader/releases) · [Code signing policy](docs/CODE_SIGNING.md) · [Privacy policy](docs/PRIVACY.md)

A [Microsoft Store MSIX build](docs/STORE.md) is in preparation. There is no certified Store release yet. The GitHub release below remains unsigned.

**[Download 0.8.4 for Windows x64 · ZIP with quick start](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.8.4/Timeline-Downloader-windows-x64.zip)** · [Standalone EXE](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.8.4/Timeline-Downloader.exe) · [SHA-256 checksums](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.8.4/SHA256SUMS.txt) · [Release notes](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.8.4)

> [!IMPORTANT]
> **0.8.4 is unsigned.** Use it only if your organization permits it. If Windows blocks the app, give IT the [release notes and checksums](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.8.4). If signing is required, see the [managed installation guide](docs/ADMIN.md#build-a-signed-managed-installer). Live customer approval, sign-in, scheduled runs and 180-day coverage still need [tenant validation](docs/VALIDATION.md).

**Only Process events?** Open **Coverage**. A category marked **Pending** still has a queued interval to check. Keep the app connected while it retries. If a previous build left a queued case, reconnect with the same account and open the matching local snapshot. [Recover an incomplete timeline](#seeing-only-process-events)

Open [Threat Hunting](docs/HUNTING-ROADMAP.md) to review prioritized findings, trace an event, check a local indicator list, compare network baselines or run a scoped KQL query.

**Testing the Entra setup?** Extract the ZIP, launch `Timeline-Downloader.exe` and choose **New collection → Continue with Windows**. If you need approval, choose **Ask IT for access**. [See the walkthrough](docs/PUBLISHER.md#analysts).

| What would you like to do? | Start here |
| --- | --- |
| Learn the interface without signing in | [Try the sample](#try-the-sample) |
| Test a Windows installation without work data | [Run five offline checks](#check-readiness) · [Analyst walkthrough](docs/OFFLINE.md) |
| Resume an interrupted collection | [Open the recovery queue](docs/RECOVERY.md) |
| Work with files you already have | [Open existing files](#open-existing-files) |
| Connect using your work account | [Sign-in and administrator approval](docs/PUBLISHER.md) · [Five read-only checks](docs/CHECK-ACCESS.md) |
| Use your organization's own client | [Guided registration and administrator automation](docs/ENTRA.md) |
| Collect activity with your work account | [Connect](#connect-to-microsoft-defender) |
| Check local setup and access | [Readiness](#check-readiness) |
| Investigate older activity | [Request up to 180 days](#request-up-to-180-days) · [Options without Sentinel](docs/HISTORY.md) |
| Review findings or check indicators | [Threat Hunting](docs/HUNTING-ROADMAP.md) · [Try the sample hunt](#review-a-finding) |
| Get help from IT or set up a team | [Copy an IT request](docs/ADMIN.md#request-for-it) · [Administrator guide](docs/ADMIN.md) |

![Sample timeline with an activity chart, searchable event list and selected process details](docs/images/timeline.png)

## Try the sample

Run `Timeline-Downloader.exe` on Windows x64 with the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/). The app opens with **2,184 synthetic events**. You can practice without a Microsoft account.

1. Open **Alerts & incidents → By incident**. Find **Incident 2048**. Two alerts share this incident ID.
2. Select one alert and choose **Surrounding activity · ±15 min**. The timeline shows events from all devices in that interval. Check the device and account before linking nearby activity to the incident.
3. Select a row. Compare **Overview** with **Raw JSON**, then add a note or bookmark. Use **Clear all** to remove the time filter.
4. Press **Ctrl+F** and search for `WKSTN-042`. Choose **Save view** to keep the search, then **Save case** to keep your work. Reopen it from **Investigations → Open case**.

Return to the example anytime with **Help & about → Open sample data**. Save your current investigation first.

## Open existing files

Select **Import files** and choose related JSONL, NDJSON, CSV or TSV files together. Gzip is supported. This runs locally and replaces the active timeline. Open **Coverage** to check for skipped rows, missing timestamps and duplicate records. Keep the original files. See [formats and evidence handling](docs/REFERENCE.md#file-formats-and-data-handling).

The first import opens in **Downloads** when available. During this session, the app remembers your import folder separately from the folder you use to save and open cases. Canceling an import leaves the current investigation open.

### Review a finding

Select **Threat Hunting → New task action changed** in the sample. Open records **#805** and **#806** and compare the arguments. Choose **Trace activity** to separate supported links from nearby events. To practice matching, paste `portal.example.test` into **Indicators** and choose **Add and match**. The result links to network event **#808** and process **#807**.

![Sample Threat Hunting workspace showing the changed task, priority, recorded evidence and next check](docs/images/hunting.png)

### Seeing only Process events?

Open the original file or reopen the saved case in the current version. The app recalculates all seven categories from the stored records. Select **Coverage** next to **Export** and check **Events by category**.

| What you see | What to do |
| --- | --- |
| Microsoft Graph limited the collection | Keep the app open and connected. Watch the countdown and the events saved. Queued collections resume automatically. For an older case without a queue entry, choose **Connect and retry gaps** or **Retry gaps** once. |
| Coverage shows Network or File events but the timeline shows zero | Select that count in **Coverage**. This clears searches, record selections and date filters and opens that category. |
| Only Process has records in an import | Check for skipped rows and excluded files. If the export was filtered, choose **Export → Entire timeline** in the original case or import related files together. |
| You want to check Defender for missing activity | Save your case and choose **Coverage → Prepare full device collection**. Review the device names and UTC range, then choose **Check sources**. All seven device tables and alert evidence start selected. Starting collection opens a separate timeline. |
| You reopened a live collection | Under **Coverage → Observed history by table**, check `DeviceNetworkEvents` and `DeviceFileEvents`. **Count unknown** means there was no successful count. Review failed and unqueried intervals. For tables omitted from the original request, use **New collection**. |

Imported files appear by filename. A zero count describes the records in the case. It cannot establish whether other activity occurred. [How categories and source counts work](docs/REFERENCE.md#what-coverage-means)

## Check readiness

After software approval, open **Readiness**. Expand **Offline checks** to see the five results. The sample runs separately from your investigation. If a check fails, its row explains what to try. **Skipped** means an earlier step prevented that test. Choose **Recheck PC** to run the checks again without connecting to Microsoft.

**Copy offline results** places the version and check outcomes on your clipboard. The summary omits case contents, file paths, account names and device identifiers. Nothing is sent. [See the test records and expected results](docs/OFFLINE.md).

The Windows sign-in component, application signature or Store origin, and Microsoft access appear separately. A passing offline check establishes local behavior only.

- **Built in** means the shared application ID is included. Your organization still controls approval and Defender access.
- **IDs supplied** means the identifiers have the expected format. An approved managed installation supplies and locks them for you.
- **Check 180-day history** starts a guided review with the automatic source selected. Choose a target and select **Check sources** to contact Microsoft. This step checks counts and matching dates. You can close the review without downloading event records.
- **Latest source check** keeps the results in this session until you run another check or disconnect. Expand a table for exact dates and access errors. **Coverage** shows the outcome of a downloaded investigation.

<details>
<summary>See the local checks before sign-in</summary>

![Readiness with all five offline checks expanded and Microsoft history options shown separately](docs/images/readiness.png)

</details>

## Can I use my work account?

**Yes, if your organization has already approved access for this app.** Windows single sign-on identifies you. Microsoft Entra controls what the app may request. Defender controls which data you may read.

Your organization must allow the desktop app and its sign-in component, approve [delegated ThreatHunting.Read.All](https://learn.microsoft.com/en-us/graph/permissions-reference#threathuntingreadall), and give you Defender Advanced Hunting access to the intended devices and tables. See the [five read-only checks](docs/CHECK-ACCESS.md).

## Connect to Microsoft Defender

**Start with New collection.** Timeline Downloader connects to Defender XDR through Microsoft Graph. You'll choose devices or users after sign-in.

| What you see | What to do |
| --- | --- |
| **Continue with Windows** and **Set up my organization** | Sign in with your work account. Microsoft identifies your organization. No registration IDs are needed. |
| Microsoft asks for approval | Use **Request approval** if Microsoft offers it. Otherwise select **Ask IT for access → Copy request for IT** and send it through your help desk. Try signing in again after approval. |
| You're the Entra administrator | Use **Set up my organization** on your own approved PC. [Check the public app ID](docs/PUBLISHER.md#customer-administrators) and permissions, then choose **Review in Microsoft**. If you approve, Microsoft adds the enterprise application for your team. |
| The app asks for two IDs | You're using the older public release or an organization-owned build. Follow [organization-owned setup](docs/ENTRA.md). Use an existing approved registration if available. |
| An organization-managed notice | Your IT team configured the app. Use your work account. |

**Version check** · Open **Help & about** and look for **Windows 0.8.4**. Windows file properties show 0.8.4.0. In the public build, **Readiness → Entra registration** shows **Built in**. Microsoft has yet to verify the Entra publisher. Keep the original build and registration available for live updates to existing cases.

Use one authorized test device with a known recent event. Save your current case first. The app connects to the Microsoft public cloud without private browsing, cookie copying or file transfers.

1. Choose **New collection → Windows sign-in**. Enter the two IDs locally if prompted. Leave **Include Graph alert details and linked incidents** off for this first check.
2. Select **Continue with Windows** and complete any Microsoft prompts. Check the account shown. If needed, disconnect and select **Choose a different work account**. Never paste passwords, cookies, tokens or client secrets into Timeline Downloader.
3. Under **Devices**, enter the device's full DNS name or Defender device ID. Choose **Last 24 hours**. For a full device timeline, leave **Activity tables · 7 of 7 selected** and **Include alert evidence** on. If you select only `DeviceProcessEvents` for a limited access test, expect only process activity.
4. Choose **Check sources**. Check the target, UTC interval, counts and observed dates. If just one table returned matches, the app flags it before collection. Review failed checks separately. If the results look right, select **Start collection**.
5. Open **Coverage** and compare a known event with the same table and UTC interval in Defender. Use **Help & about → Disconnect** when finished.

For user activity, enter a sign-in name or Entra object ID under **User accounts**. See [supported targets and tables](docs/REFERENCE.md#targets). If your organization approved **Default browser** sign-in, you can use a normal browser window with its [registered redirect](docs/ADMIN.md#configure-windows-sign-in).

![Windows sign-in, IT request and administrator setup](docs/images/shared-connection.png)

## Request up to 180 days

Choose **Readiness → Check 180-day history**, or select **Last 180 days** in a new collection. For a different window, select **Time range (UTC) → Choose number of days** and enter 1–180, or select **Custom range**. Start with **History source → Automatic · Microsoft Graph**. There is no need to configure streaming, export files or know your retention policy in advance.

| Source | When to choose it |
| --- | --- |
| **Automatic** | Start here. Microsoft Graph searches Defender and any connected primary Sentinel workspace you can access. |
| **Log Analytics workspace** | Your organization already retains the selected tables in a specific queryable workspace. Enter its workspace ID. |
| **Sentinel data lake** | Experimental. Use only with an approved workspace, query access and a separate validation plan. |

Check costs before querying a workspace. Even **Check sources** can incur Azure charges. If you already use a workspace, **Choose the boundary** lets you set the handoff in days. Base it on the shortest confirmed hunting range in the selection. Run tables separately when they need different settings.

[Defender can display 180 days in the portal](https://learn.microsoft.com/en-us/defender-xdr/data-privacy). [Advanced hunting](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-overview) typically covers 30 days, or up to 90 for eligible data. Older events must already be queryable. [Enabling extended retention today](https://learn.microsoft.com/en-us/azure/sentinel/manage-table-tiers-retention-isoc) cannot recover expired history.

**Without Sentinel**, choose **Automatic** first. See [how to check for existing history and build a longer record](docs/HISTORY.md). Daily collection can accumulate events going forward. It cannot retrieve data that has already expired.

**Check sources** tests each table for the signed-in analyst. A full request checks the most recent 30 days, days 31–90 and days 91–180 separately. When Graph explicitly rejects a time range, the app tries smaller intervals within your request. The earliest match shows what was observed. Empty periods can mean quiet days or unavailable history. Failed checks stay visible as gaps. To verify the full range, [compare known events and counts](docs/VALIDATION.md#verify-180-days-without-file-transfers), including a record close to day 180.

<details>
<summary>See an example where only the first two periods returned matches</summary>

![Source checks with matches in the recent periods and unconfirmed older history](docs/images/history-review.png)

</details>

## When only part of the request works

- If sign-in requests additional consent for alert or incident details, **Try hunting only** requests just the hunting permission. You can still include alert evidence where available.
- **Collect available intervals** collects only the table periods that passed. Missing intervals remain in **Coverage**. After access is restored, use **Investigations → Retry gaps**. If all checks fail, collection stays disabled.
- **Review the last 30 days only** returns to the scope screen with the targets preserved. Review and confirm the shorter request yourself.
## Check your results and keep collecting

### Follow the collection through the final check

1. **Start once and stay connected.** If Graph limits a request, the app saves verified intervals, waits for the service retry time and makes additional passes automatically. You can work with the saved events while it waits. After a restart, reconnect with the original work account.
2. **Open Coverage → Graph recovery** if a rate limit occurred. Each entry identifies the table, UTC range, and whether Graph limited that request or another request caused it to wait. You can see the retry count and outcome even after recovery.
3. **Read Collection completeness.** The app asks each accessible source for a fresh count by table and UTC day, including partial days. It compares those counts with the saved records. If the source has more rows, it requests the affected period again, checks the earlier evidence, appends only missing records and checks the count again. An extension checks the new time range shown in the report.

| Status | What it means |
| --- | --- |
| **Recovering** | Another pass is pending. The status bar shows the current work or earliest retry time. Leave the app open and connected. |
| **Complete** | Saved and accessible source counts matched for the range shown. Matching counts cannot prove identical events or historical retention. |
| **Incomplete — Attention Required** | Review **Different**, **Unavailable** and any missing access in Coverage. Original records remain intact. Use **Retry gaps** after resolving the issue. |

**Both empty** means both counts were zero. An unavailable source has no confirmed count. The app cannot restore expired data or guarantee when Graph will accept requests. Optional workspace checks and retries may incur charges.

**Keep the report.** Save the encrypted case or export the coverage report. The technical HTML report and evidence ZIP also include recovery details. Secure unencrypted exports. **Compare again** is an optional read-only check for later changes. It preserves the automatic result.

**Collect after closing the app.** After a recent collection using Windows sign-in, choose **Investigations → Schedule this case**. Pick a local time and confirm **Create Windows schedule**. Stay signed in to Windows. **Open latest** shows the separate encrypted copy. **Stop schedule → Stop and keep case** removes the Windows task and retains the copy. Stop it before moving the executable or upgrading.

**Only while using the app.** Select **Add new activity daily while this case is open** during review to use the active connection instead. Closing the app stops this option. [Learn how both modes work](docs/HISTORY.md#accumulate-history-without-file-transfers).

<details>
<summary>See the daily comparison and Windows schedule with example data</summary>

![Comparison flags two daily differences despite a matching overall total](docs/images/source-comparison.png)

![Daily Windows schedules and the encrypted copy in Investigations](docs/images/daily-schedules.png)

</details>

## Investigate and save

| Goal | What to use |
| --- | --- |
| Narrow a busy timeline | Select a chart bar to zoom, a category to filter or a red diamond to see alert evidence. |
| Trace a process | Select a process to see the recorded parent, grandparent, PIDs and command lines. **View parent event** opens a verified match in the case. **Back to event** keeps your filters. |
| Read a PowerShell event | Search for `PowerShell script block` in the sample. Expand the recorded text, check the contributing records and use **Fields** to find individual values. [Explore the event details](docs/REFERENCE.md#event-details). |
| Follow an entity | Open **Entities** to explore devices, accounts, files, network activity and processes. Use **Compare** to inspect counts before and after a UTC time. |
| Understand an alert | **Include alert evidence** uses hunting access. [Optional Graph permissions](docs/ADMIN.md#optional-access) add alert details and linked incidents. |
| Inspect a scheduled task | Search for `scheduled task` and select a row. **Overview** shows the recorded name, executable, arguments, script references and working directory. [Try it with the sample](docs/REFERENCE.md#scheduled-task-details). |
| Recover interrupted work | Reconnect with the original work account, app registration and sign-in method. Open the queued snapshot in **Investigations** to follow progress. Use **Resume** only for a paused job. [Troubleshoot case access](docs/REFERENCE.md#reconnecting-to-a-case). |
| Keep a live case current | Choose **Collect new activity** for a single update or opt into a daily schedule in **Investigations**. [How updates work](docs/REFERENCE.md#recovery-and-future-history). |
| Share findings | **Export** can save filtered events. **Reports** covers the entire case, even with filters applied. |

Save edits to an encrypted `.tdcase` file and reopen it on the same PC with the same Windows account. To identify the app that exported an evidence ZIP, open `manifest.json` and check `ApplicationVersion`. The separate `Version` field identifies the evidence format.

**Event exports, reports, evidence ZIPs and clipboard data are unencrypted.** Keep them in approved storage and out of public GitHub issues.

## Troubleshooting

When Microsoft denies an action, the app explains the required access, checks you can make yourself and who can help. An **HTTP 403** confirms denial but may leave the cause unknown. **Copy request for IT** puts a short note on your clipboard without your IDs, account names or timeline records. Nothing is sent automatically. [Read an example](docs/CHECK-ACCESS.md#understand-an-access-message).

| What you see | What to check |
| --- | --- |
| Windows blocks the executable or sign-in component | Ask endpoint support to review both files under your organization's software policy. |
| Microsoft asks for administrator approval | Check the [registration and consent](docs/ADMIN.md). Changing browsers cannot supply missing consent. |
| Sign-in succeeds but a table is unavailable | Check your Defender role, table access and target scope. For a workspace, confirm its ID and query permissions. |
| Counts are low or a period is empty | Confirm the exact identifier, UTC interval, filters and retention. Review **Coverage** for failed windows and missing targets. |
| A large collection uses too much memory | Start with fewer tables, a shorter interval or a single target. The working index stays in memory. |

[Administrator guide](docs/ADMIN.md) · [Live test checklist](docs/VALIDATION.md) · [Collection and file reference](docs/REFERENCE.md) · [Build from source](docs/REFERENCE.md#build-and-release)

## Credits

This desktop adaptation is based on [Matthieu Gras's Timeline Downloader](https://github.com/matthieugras/timeline-downloader/tree/3aaad38f15290690e9ea60a75456612c5d822b09) and [his article on Defender timelines](https://www.binaryanalys.is/posts/defender_timeline/). It adapts the Go time splitting and JSON Lines writer, replaces the CLI and authentication path, and reads existing device and identity JSONL exports. See the [MIT license](LICENSE) and [third-party notices](frontend/src/notices.txt). This is an independent project with no Microsoft affiliation.
