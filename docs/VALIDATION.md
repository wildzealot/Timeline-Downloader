[Timeline Downloader](../README.md) / Live test checklist

# Live tenant validation

**Status for 0.5.0 Preview 1** — Local and simulated checks passed. Windows sign-in to a real tenant and collection of real 180-day history are still unverified.

Use this checklist on an authorized Windows workstation. You can complete it without sending the project maintainers tenant access, identifiers or raw data. Check sign-in, read access and historical coverage separately.

## Before the run

Use the [five work account checks](CHECK-ACCESS.md) to separate what you can verify yourself from what needs an owner’s approval.

- [ ] For a managed deployment, verify the approved package signer, version and hash against IT's internal record. Check the ID fields are replaced by an organization-managed notice. For the public download, verify that your organization approves the [unsigned preview](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.5.0-preview.1) and its sign-in component. Compare the executable with the [published checksum](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.5.0-preview.1/SHA256SUMS.txt). Leave normal browser and sign-in policies in place.
- [ ] Confirm that the [desktop registration and delegated consent](ADMIN.md#configure-windows-sign-in) already exist. Have the two registration IDs ready to enter **locally**. If these are missing, use the [internal request](ADMIN.md#request-for-it).
- [ ] Choose one authorized test device or account. Find one event in a table you can independently read in Defender, preferably within the past 24 hours. Record its UTC time, action and target in your approved internal notes.
- [ ] For the history test, check that the same table and target have known activity in each period below. Confirm the existing source, permitted date range and any workspace query costs. You can finish the sign-in test even if older history is unavailable.

## Verify Windows sign-in

1. Open **New collection → Windows sign-in**. Enter the two public IDs if prompted. Leave **Include Graph alert details and linked incidents** off. Choose **Continue with Windows**. Complete any Microsoft prompts yourself.
2. Confirm that **Choose what to collect** appears and **Signed in as** shows the intended account. Verify you used the approved directory. This establishes sign-in only.
3. Under **Devices** or **User accounts**, enter just the approved target. Choose **Last 24 hours**, clear **Include alert evidence**, and select only the known table under **Activity tables**. Select **Check sources**.
4. Confirm the scope, then **Start collection**. Check **Coverage**. Find the known event and compare its UTC time, target and action with the independent source. This verifies read access for that table and target.
5. Use **Help & about → Disconnect**. Reopen **New collection**, select **Choose a different work account** and open the Microsoft account picker. Cancel the picker and confirm that your investigation remains intact. Reconnect with the approved account.

If approval is requested or access is denied, record which step stopped. Review the [setup guide](ADMIN.md) before continuing. Use only normal Microsoft sign-in prompts.

## Verify 180 days without file transfers

1. Open **Readiness → Check 180-day history** for the same target and table. Select **Automatic** for the available Graph history, or select the approved workspace for older history. Keep **Start workspace history** at 30 days unless you have independently confirmed extended hunting access to 90 days for the selected table.
2. Choose **Check sources**. Expand the table under **Observed history by table**. Record the exact UTC boundaries, source and counts shown for each period. Independently check the same target and table in the authorized Defender or workspace interface. Use the same inclusive start and exclusive end. Keep identifiers, counts and timestamps in your internal record.

   | Period | What to compare |
   | --- | --- |
   | Most recent 30 days | Known recent event and total matches |
   | Days 31–90 | Known mid-range event, totals and continuity across the first boundary |
   | Days 91–180 | Totals, continuity across the second boundary and a known event near day 180 |

3. Choose **Start collection**. In **Coverage**, inspect incomplete windows, missed targets and duplicate records. Compare retrieved events against the independent results, including events on both sides of each source change. Investigate any count difference, including delayed ingestion.
4. Record a separate outcome for each period. A successful request for 180 days proves only that the request ran. If the oldest known activity is 110 days old, the remaining 70 days are unverified. Repeat for other approved targets and tables before extending the claim.

If a period failed, **Collect available intervals** leaves a gap. Confirm the dates remain visible in **Coverage**. After access is restored, choose **Retry gaps** and compare the new coverage. If no period succeeded, check that **Start collection** stays disabled. Avoid changing access settings just to simulate a failure.

## Optional workflow checks

- To check **recovery**, pause after several successful windows. Open the latest encrypted snapshot in **Investigations**, reconnect to the same tenant and choose **Resume collection**. Verify the final counts against the source.
- To check **alert links**, connect with the approved optional permissions and compare a known alert and incident ID with Defender. Check that nearby activity is presented separately.
- To check **daily updates**, enable daily collection for a recent completed case. Keep it open, connected and idle through the next scheduled update. Verify that the end time advances, a snapshot is saved and notes and bookmarks remain. Disconnect and confirm that daily updates stop.

## Report the result

Keep the detailed record inside your organization. For help, share only an approved, sanitized summary. Do not post account names, tenant or application IDs, device names, workspace details, screenshots, raw logs or case files in public issues. Never share passwords, verification codes, cookies, tokens or client secrets.

Copy this template and keep the applicable choices. A period passes only when the independent evidence and counts agree for the tested scope. Mark empty or inaccessible history **unverified**. Record an unexplained difference as **mismatch**.

```
App version and Windows version
Windows sign-in                passed / blocked / untested
One-day event comparison       matched / mismatch / unverified
History source                 automatic / Log Analytics / data lake
Days 1–30                      matched / mismatch / unverified
Days 31–90                     matched / mismatch / unverified
Days 91–180                    matched / mismatch / unverified
Known event near day 180       matched / missing / unavailable
Incomplete collection windows  none / present / untested
Step that stopped, if any
Sanitized error code, if any
```

A passing run applies only to the tested tenant, data sources, tables and dates. It cannot establish parity with every event visible in the Defender portal.

[Back to the user guide](../README.md) · [Admin setup](ADMIN.md) · [Coverage details](REFERENCE.md#what-coverage-means)
