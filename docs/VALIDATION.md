# Live tenant validation

This preview has passed local checks using synthetic records. Windows account selection, real Defender results and extended history still need validation in an authorized tenant. Keep live evidence and identifiers in your organization's approved storage. Do not upload them to a public issue.

## Before the run

- Use a test workstation where your administrator approves the application and its sign-in component. Leave the organization's browser policies in place.
- Confirm the [Entra registration and delegated permissions](../README.md#connect-to-microsoft-defender). Use a test account with read access to the selected tables. Have a known test device or user and an independently verified event time for each period you want to check.
- Check retention for each table with the tenant administrator. If using an existing workspace, confirm query access and approval for possible charges. The app does not provision a workspace or change retention.
- Record the executable version and SHA-256, tenant alias, UTC start and end, table selection and intended source for each period. Use aliases for any shared summary. Keep credentials and sign-in prompts private.

## Verify Windows sign-in

1. Open **New collection** and enter the public IDs. Select **Continue with Windows**. Confirm the expected work account and tenant. Complete any Microsoft prompts. The app should never ask for a password, cookie or token.
2. Disconnect. Enable **Choose a different work account** and open the Microsoft account picker. Cancel it and confirm that the previous investigation is intact. Reconnect with the authorized test account.
3. Collect one table for the last 24 hours. Match a known event against an independent authorized query for the same UTC interval, device or user and table. Check event time, identity and action.
4. If enabled, compare an alert and its incident ID with the source. Treat events shown by **Surrounding activity** as time context.

## Verify 180 days without file transfers

1. Choose **Last 180 days**. Select **Automatic** for a connected analytics source or an approved workspace for older history. For a workspace, use the 30-day boundary unless every selected table has confirmed extended hunting coverage to 90 days.
2. Run **Check sources** and compare the results against independent queries. Use the same inclusive UTC start and exclusive end. Check the recent 30 days, days 31–90 and days 91–180 separately for each table. Record earliest and latest matches and any permissions or retention gaps. An empty period alone cannot establish availability.
3. Start collection. Pause after several successful windows, reopen the latest encrypted snapshot from **Investigations**, then resume. Review **Coverage** for missing windows, counts, targets and duplicates. Check known records on both sides of each source boundary and one near the start of the requested range. Account for ingestion delays in any count comparison.
4. For a completed case, enable daily updates. Leave the case open, connected and idle through the next scheduled update. Confirm the time range advances, a new snapshot appears and existing notes and bookmarks remain. Disconnect and confirm that updates stop.

## Report the result

Record a separate result for each account flow, source, table and time period. Mark missing access, a lack of independent evidence or unavailable retention as unverified. Record any mismatch with the UTC window and counts. A successful test covers only the sources, tables and tenant configuration tested. It cannot establish parity with every event in the Defender portal.
