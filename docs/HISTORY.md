[Timeline Downloader](../README.md) / Historical coverage

# Investigate up to 180 days without Sentinel

A request for 180 days can succeed with only a few days of matches. For each table, separate the date range you requested, the range the service allows you to query and the oldest event it actually returned.

## Start without a stream or workspace

Use **Automatic · Microsoft Graph** with your own approved work sign-in. Start with the range you need. For example, choose **Time range (UTC) → Choose number of days** and enter 45. Choose **Check sources** before downloading. The app tests the selected tables separately. It makes a limited number of smaller requests if Graph explicitly rejects the time range. It leaves unresolved intervals visible.

An analyst who sees 43 days of process activity and 14 days of sign-ins has evidence of those events. The app cannot infer either table's retention policy from that result. Run a fresh check when changing account, device, table or dates. You can use the app without creating an Azure destination.

In builds after Preview 1, a moving cutoff can split a download or comparison during the run. For example, if the oldest two days of a seven-day request have become inaccessible, the app tries to keep the newer five days. Check the exact times under **Coverage**. The app leaves any unresolved part of the boundary minute in the gap. **Retry gaps** skips dates already saved successfully. [How the app checks the cutoff](REFERENCE.md#what-coverage-means).

## What to verify in Defender

Use a work account with existing read access. Keep your organization’s targets, counts and timestamps in your internal case notes.

1. In the [Defender portal](https://security.microsoft.com/), choose an authorized test device and look for known activity on its [device timeline](https://learn.microsoft.com/en-us/defender-endpoint/investigate-machines#investigate-device-timeline). Note an event type and UTC date near each of the 30, 90 and 180-day boundaries when available.
2. Open **Hunting → Advanced hunting**. Check the available dates for the same device and table using your normal read-only workflow. A shorter range in hunting is possible even when the device timeline shows older activity.
3. Skip the next two steps if there is no stream. Otherwise open **System → Settings → Microsoft Defender XDR → Streaming API**. Look for an existing [Azure Storage destination](https://learn.microsoft.com/en-us/defender-xdr/streaming-api-storage) or [Event Hubs stream](https://learn.microsoft.com/en-us/defender-xdr/streaming-api). Check whether the event type was included. Do not create or edit anything. A hidden page leaves this unknown.
4. For an existing stream, ask its owner to verify the oldest retained event for the table, coverage gaps and permitted access. A configuration entry alone cannot show whether the destination still holds the records. A downstream archive may exist even if the stream is no longer active.

## What can be retrieved now?

| Available source | What it can establish |
| --- | --- |
| Device timeline in the portal | [Defender retention](https://learn.microsoft.com/en-us/defender-xdr/data-privacy) can extend to 180 days. The [published endpoint API list](https://learn.microsoft.com/en-us/defender-endpoint/api/exposed-apis-list) does not document an equivalent full device timeline download. |
| Advanced hunting | [Microsoft documents](https://learn.microsoft.com/en-us/defender-xdr/advanced-hunting-overview) a usual 30-day range and up to 90 days for eligible data. Timeline Downloader checks the selected dates using [Microsoft Graph](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0). |
| Existing stream and retained archive | Defender can send selected events directly to Azure Storage or Event Hubs without Sentinel. This preview has no direct reader for those destinations. A future connector would need approved read access, validated event mappings and agreement on costs. |
| Local snapshots | Earlier automatic collections can retain historical events for later investigation under the original Windows account. The app cannot recreate an event it never collected after all accessible sources have lost it. |

Microsoft describes streaming new events to a destination. Its documentation does not promise a retroactive copy of the previous 180 days. A new stream should be treated as future collection. Provisioning or changing destinations requires organizational approval and can incur charges.

## Check the available range in the app

1. With an approved installation and registration, choose **Readiness → Check 180-day history**. Enter the same target and select the relevant table. Leave **Automatic** selected. No workspace ID is required.
2. Choose **Check sources**. Under **Observed history by table**, expand the table for each interval’s dates, counts and access results. Compare the known events from your internal notes. Close the review to stop before collecting events.
3. A match 172 days before the end proves a matching event at that time. The earlier eight days and quiet intervals still need independent evidence. Empty results can reflect a quiet device, incomplete telemetry, permissions or retention.
4. Choose **Start collection** to retrieve accessible events. If a query failed, **Collect available intervals** preserves the gap. **Review the last 30 days only** prepares a fresh, shorter scope using the same targets. Select **Check sources** again to confirm it.
5. On a completed live case use **Coverage → Compare with source**. Investigate differences by day and table. Compare actual **Coverage** with the [live verification checklist](VALIDATION.md#verify-180-days-without-file-transfers). Recheck failed intervals with **Investigations → Retry gaps** after access is restored.

## Accumulate history without file transfers

Select **Add new activity daily while this case is open** on a successful review. A completed, recent case can also opt in from **Investigations**. The app extends the timeline every 24 hours using the active connection and saves encrypted snapshots. It leaves a 30-minute delay for ingestion. Very late events can still be missed.

Keep the case open and connected for this option. Closing the app, switching cases, disconnecting or an update failure stops it. After a break, open the latest snapshot and use **Collect new activity** before the source expires.

### Let Windows update a separate copy

1. Complete a collection with **Windows sign-in** in version 0.6 or later. Resolve gaps and bring the case up to date. Turn off the open-case option.
2. Choose **Investigations → Schedule this case**. Name the copy and choose a time on this PC. Review the account and scope. Select **Create Windows schedule**. The app checks that the same account can sign in silently before registering a task.
3. You may close the app. Stay signed in to Windows and keep the PC online at the chosen time. The task extends a separate encrypted copy using recent Graph activity. It leaves a 30-minute ingestion delay. Edits made later in the open case stay separate.
4. Check **Daily schedules** in **Investigations**. Choose **Open latest** and verify the end time, activity and coverage. Use **Save case** for a point-in-time copy. When you see **Overdue**, check the PC, sign-in and Windows task. When paused, review access and the missing dates.
5. **Disconnect** pauses schedules for the connected Windows account. **Stop schedule → Stop and keep case** removes the task and keeps the encrypted case. To restart, open the latest copy, reconnect with the original account, catch up and create a new schedule. Stop schedules before moving or updating the executable.

See [scheduling and recovery details](REFERENCE.md#recovery-and-future-history). Manage saved data under your organization's retention rules. The app does not delete snapshots automatically at 180 days.

For example, starting with 30 days of available events and adding 150 more days can build a six-month record if queries continue to succeed. This does not fill any earlier gaps.
