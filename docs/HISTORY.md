[Timeline Downloader](../README.md) / Historical coverage

# Investigate up to 180 days without Sentinel

A request for 180 days can succeed with only a few days of matches. For each table, separate the date range you requested, the range the service allows you to query and the oldest event it actually returned.

## What to verify in Defender

Use a work account with existing read access. Keep your organization’s targets, counts and timestamps in your internal case notes.

1. In the [Defender portal](https://security.microsoft.com/), choose an authorized test device and look for known activity on its [device timeline](https://learn.microsoft.com/en-us/defender-endpoint/investigate-machines#investigate-device-timeline). Note an event type and UTC date near each of the 30, 90 and 180-day boundaries when available.
2. Open **Hunting → Advanced hunting**. Check the available dates for the same device and table using your normal read-only workflow. A shorter range in hunting is possible even when the device timeline shows older activity.
3. If available, open **System → Settings → Microsoft Defender XDR → Streaming API**. Look for an existing [Azure Storage destination](https://learn.microsoft.com/en-us/defender-xdr/streaming-api-storage) or [Event Hubs stream](https://learn.microsoft.com/en-us/defender-xdr/streaming-api). Check whether the event type was included. Do not create or edit anything. A hidden page leaves this unknown.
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
5. Compare actual **Coverage** with the [live verification checklist](VALIDATION.md#verify-180-days-without-file-transfers). Recheck failed intervals with **Investigations → Retry gaps** after access is restored.

## Accumulate history without file transfers

Select **Add new activity daily while this case is open** on a successful review. A completed, recent case can also opt in from **Investigations**. The app extends the timeline every 24 hours using the active connection and saves encrypted snapshots. It leaves a 30-minute delay for ingestion. Very late events can still be missed.

Keep the case open and connected. Closing the app, switching cases, disconnecting or an update failure stops the schedule. After a break, open the latest snapshot and use **Collect new activity** before the source expires. Check coverage and re-enable daily updates. Manage snapshots under your organization's retention rules. There is no unattended service or automatic 180-day deletion.

For example, starting with 30 days of available events and adding 150 more days can build a six-month record if queries continue to succeed. This does not fill any earlier gaps.
