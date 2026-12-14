[Timeline Downloader](../README.md) / Collection recovery

# Recover a collection in 0.8.2

Open **Investigations → Recovery queue**. Expand **Progress by table** to see which tables have saved events and which still have gaps. **Count unknown** means a query did not finish. An empty result means the service returned zero matching rows for the interval it could read.

| Situation | What to do |
| --- | --- |
| Graph limits **Check sources** | Review the selection, then choose **Queue collection**. Checking sources alone never authorizes a download. |
| **Waiting** | Keep the app open and connected. Hunting, archive queries and alert details have separate retry times, shown in local time. You can investigate the events already saved. |
| **Reconnect** | Connect the same account, directory and sign-in method. Re-enable alert details if the case requires them. Reopening the app alone does not sign you in. |
| **Paused** | Choose **Resume** when ready. Previously committed windows are skipped and Microsoft’s retry time still applies. |
| **Ready** | Save any new notes in the current case first. Choose **Open updated case**. Check **Coverage** before drawing conclusions. |
| **Review** | Open the snapshot. Inspect failed intervals, table access, retention and alert warnings. Resolve the issue, dismiss the queue entry and use **Retry gaps** if appropriate. |
| An older case has no queue entry | Open **Coverage** and use **Connect and retry gaps** or **Retry gaps**. The new build saves the recovery request. |

The working copy and the recovery snapshot are separate. Annotations saved before a retry travel with that case. Later edits in an open copy stay there. Save them before switching snapshots. An extra file chosen at collection time is a point-in-time copy. Automatic recovery writes to the local library.

**Pause** stops automatic work. **Dismiss and keep case** removes the queue entry. The local case remains under **Local snapshots**. Stop a schedule or folder monitor before deleting its snapshot.

## Keep investigating during recovery

You can use **Save case**, **Export** and the **Reports** page while a separate snapshot updates in the background. Canceling a save or export leaves the recovery running. Choose another file name if the app identifies your destination as a managed snapshot. The current investigation stays open until you choose a replacement.

If one case is busy in another instance, the collector checks for other eligible work. An interrupted transfer or a changed count delays its own case. A service-wide retry instruction still applies across collections for that account. If a wait expires while you review the source checks, queuing the collection uses the elapsed time.

## What the collector checks

- The app saves the approved scope before its first collection request. Each verified interval is encrypted on this PC. After interruption, it checks the case owner, scope, saved records and interval sequence before continuing.
- Requests rotate among tables. The planner alternates the oldest and newest windows. When a large response needs subdivision, other tables get a turn first.
- Microsoft can throttle a tenant for an extended period. The app follows [Microsoft Graph retry guidance](https://learn.microsoft.com/en-us/graph/throttling), uses increasing delays when a retry time is absent and slows the request rate after throttling. A retry time is the earliest eligible attempt. It cannot guarantee uninterrupted delivery.
- The app avoids concurrent collection of the same target and table selection. Overlapping active requests with that selection are held for the same account. Completed windows within the case are subtracted before requesting data. Different target lists or different table selections can still overlap.
- The collector compares returned rows with source counts by UTC day inside each interval before saving it. Mismatches get up to three automatic recovery rounds. The separate **Compare counts** action can check for later changes. Matching totals cannot prove identity of individual events or completeness of upstream sensor data.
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
