[Timeline Downloader](../README.md) / Collection recovery

# Automatic recovery in 0.8.4

**Keep the app open and connected.** Once you approve a collection, the app automatically saves verified intervals, waits out service limits and resumes missing work. You can keep using the timeline. A new collection would repeat source checks and could consume more of your organization's quota.

The status bar shows the current task, how many events have been saved, and the initial match count when available. That count is an estimate from the source check. Late arrivals, retention and changing access can affect the final total. When a service asks the app to wait, a countdown shows the earliest eligible retry. A new limit may move that time. The local queue checks for eligible work every 12 seconds.

**Pending** means a category with no saved events has at least one retryable interval. A nonzero count can also be partial. **Coverage** identifies the incomplete intervals. In **Investigations → Recovery queue**, expand **Progress by table** for more detail. **Count unknown** means a query did not finish. A successful empty result means the service returned zero matching rows for that interval.

| Situation | What to do |
| --- | --- |
| Graph limits **Check sources** | Review the selection, then choose **Queue collection**. Checking sources alone never authorizes a download. |
| **Waiting** | Keep the app open and connected. Hunting, archive queries and alert details have separate retry times, shown in local time. You can investigate the events already saved. |
| **Reconnect** | Connect the same account, directory and sign-in method. Re-enable alert details if the case requires them. Reopening the app alone does not sign you in. |
| **Paused** | Choose **Resume** when ready. Previously committed windows are skipped and Microsoft’s retry time still applies. |
| **Ready** | The matching open timeline refreshes automatically. If you switched cases, save your edits and choose **Open updated case** in Investigations. |
| **Review** | Open the snapshot. Inspect failed intervals, table access, retention and alert warnings. Resolve the issue, dismiss the queue entry and use **Retry gaps** if appropriate. |
| An older case has no queue entry | Open **Coverage** and use **Connect and retry gaps** or **Retry gaps**. The new build saves the recovery request. |

The collector updates a separate encrypted checkpoint. After a recovery pass the active timeline adopts the new records automatically, including while **Coverage** is open. A dialog for editing or exporting can defer the refresh. The app checks the owner, scope, prior event IDs, sources and record hashes before carrying your notes, bookmarks, findings and saved searches forward. A failed check leaves your open case intact and displays a warning. **Save case** to keep edits before closing or switching. A previously exported file or a second copy chosen at collection time stays unchanged.

**Upgrading from 0.8.2 or 0.8.3?** Use the same Windows profile. After a restart, reconnect using the original account and sign-in method. An existing approved queue entry can continue. Open its local snapshot to see progress in the timeline. Older snapshots cannot reconstruct previous retry counts. Opening a completed case alone makes no new Microsoft requests.

**Pause** stops automatic work. **Dismiss and keep case** removes the queue entry. The local case remains under **Local snapshots**. Stop a schedule or folder monitor before deleting its snapshot.

## Keep investigating during recovery

You can use **Save case**, **Export** and the **Reports** page while a separate snapshot updates in the background. Canceling a save or export leaves the recovery running. Choose another file name if the app identifies your destination as a managed snapshot. The current investigation stays open until you choose a replacement.

If one case is busy in another instance, the collector checks for other eligible work. An interrupted transfer or a changed count delays its own case. A service-wide retry instruction still applies across collections for that account. If a wait expires while you review the source checks, queuing the collection uses the elapsed time.

## How multiple passes work

Suppose **DeviceProcessEvents** finished, Graph rate-limited **DeviceNetworkEvents** and **DeviceFileEvents** had to wait. The app records the affected table and UTC range. It keeps the Process data available, retries Network when eligible and collects File when the hold clears. If Graph limits the next attempt too, the app schedules another pass. A service delay does not consume a count-repair attempt.

**Coverage → Graph recovery** distinguishes rate limits from deferrals. A retry counts a later pass that actually revisited the range. A deferred range can have several deferrals before its first retry. Entries from **Collection** track event downloads. Entries from **Final check** track count and repair work. The same time can appear in both, so use the timeline total for saved events. A verified range can be empty.

**Coverage → Collection completeness** shows the latest approved collection range. After the transfer passes, an independent count query checks every accessible table against the local database. Counts cover UTC days, split at the requested boundaries or where the provider changes. An extension or scheduled update verifies its own increment. Source gaps stay visible. The app skips already verified count ranges when resuming a delayed final pass.

| Outcome | Automatic response |
| --- | --- |
| The source has additional events | Read just the affected part of the day into a temporary workspace. Confirm every saved record by hash, including the number of identical copies. Append new records without changing earlier IDs or notes. Recount the source and the case. |
| The source has fewer records, the original evidence is missing from the new response, or counts keep changing | Preserve the original evidence. Allow up to three unsuccessful discrepancy checks per affected day, with automatic waits of one and two minutes between them. Unresolved differences require review. |
| Graph limits a transfer or final check | Save the retry deadline and wait. Continue retrying at eligible times while connected, even after repeated limits. An interrupted repair can resume with its missing event read. |
| Source access is denied or history expired | Identify the affected intervals. A sign-in prompt or an access change may be necessary. Failed checks never count as empty. |

**Complete** applies to accessible event counts at check time. **Recovering** means outstanding work remains. **Incomplete — Attention Required** prevents a new scheduled increment from replacing the last verified case. Optional alert or incident details have their own status. **Compare again** is an optional read-only comparison of the saved case and can incur further archive charges.

The encrypted case, exported coverage JSON and evidence manifest retain the range details. The technical HTML report includes the affected intervals. Keep exports in approved storage.

## What the collector checks

- The app saves the approved scope before its first collection request. Each verified interval is encrypted on this PC. After interruption, it checks the case owner, scope, saved records and interval sequence before continuing.
- Requests rotate among tables. The planner alternates the oldest and newest windows. For large Graph tables it uses matching source counts to size smaller intervals before downloading. Each interval still gets a fresh daily count. Retries reuse the smaller boundaries recorded in incomplete intervals and skip verified work.
- Microsoft can throttle a tenant for an extended period. The app follows [Microsoft Graph retry guidance](https://learn.microsoft.com/en-us/graph/throttling), uses increasing delays when a retry time is absent and slows the request rate after throttling. A retry time is the earliest eligible attempt. It cannot guarantee uninterrupted delivery.
- The app avoids concurrent collection of the same target and table selection. Overlapping active requests with that selection are held for the same account. Completed windows within the case are subtracted before requesting data. Different target lists or different table selections can still overlap.
- The collector also compares returned rows with source counts by UTC day inside each transfer interval before saving it. Mismatches at that stage get up to three automatic recovery rounds. Matching totals cannot prove identity of individual events or completeness of upstream sensor data.
- A 180-day request depends on the accessible retention of each table. Permission errors and expired history require review. Retry cannot create historical records. Workspaces selected for archive queries may have usage charges.

## Windows schedules

New Windows schedules start one collection per day and check every 15 minutes for pending work. Stay signed in to Windows. An incomplete update stays separate from the last verified snapshot. **Open latest** shows the verified case. The original end time stays fixed until that interval finishes. If you upgraded, stop and recreate existing schedules to enable the new retry checks.

## Optional Defender stream folder

Use **Investigations → Choose stream folder** if your organization already delivers files from [Azure Storage](https://learn.microsoft.com/en-us/defender-xdr/streaming-api-storage) or an [Event Hubs](https://learn.microsoft.com/en-us/defender-xdr/streaming-api-event-hub) consumer to a local folder. Select a dedicated folder for a single organization.

- Supported formats include Defender JSON records with `tenantId`, `category` and `properties`, plus JSON messages containing a `records` array. The reader checks JSON, JSONL and NDJSON files, including gzip. Binary Event Hubs Capture files require an upstream conversion to JSON.
- The app checks the folder and subfolders every minute while open. A changed file list, size or modification time triggers a fresh snapshot from the whole folder. Use a bounded folder that fits available memory. The snapshot retains the original record envelopes and per-file hashes.
- Choose **Open stream case** to investigate. The stream stays separate from Graph coverage. The app does not provision Azure resources, subscribe directly to a hub or download blobs from an Azure account.
- The previous snapshot is kept if a file is shortened, removed or unreadable, the folder changes mid-read or another directory's records appear. Stop and select a new folder to start a separate snapshot. Folder monitoring ends when the app closes.

## Validation boundary

Local tests use synthetic records, a simulated Microsoft transport and real Windows encryption. Production sign-in, live Graph responses, retention, scheduling against a tenant and delivery from customer-managed Azure infrastructure still need authorized [tenant validation](VALIDATION.md).
