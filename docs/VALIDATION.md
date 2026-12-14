[Timeline Downloader](../README.md) / Live test checklist

# Live tenant validation

**Windows 0.8.4** adds a mandatory final count check and a history of Graph recovery passes. The [offline checks](#what-was-tested-offline) use synthetic data. Complete recovery in a live tenant, actual table access, scheduled Microsoft queries and managed installation still require authorized validation. No result here establishes a tenant’s retention period.

Windows Task Scheduler successfully ran a temporary task with synthetic events in a separate process. Live silent sign-in and scheduled collection from Microsoft still require an authorized pilot. See [offline checks](#what-was-tested-offline) for the exact scope.

Use this checklist on an authorized Windows workstation. You can complete it without sending the project maintainers tenant access, identifiers or raw data. Check sign-in, read access and historical coverage separately.

## Before the run

Use the [five work account checks](CHECK-ACCESS.md) to separate what you can verify yourself from what needs an owner’s approval.

- [ ] For a managed deployment, verify the approved package signer, version and hash against IT's internal record. Check the ID fields are replaced by an organization-managed notice. For the public download, verify that your organization approves the [unsigned release](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.8.4) and its sign-in component. Compare the executable with the [published checksum](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.8.4/SHA256SUMS.txt). Leave normal browser and sign-in policies in place.
- [ ] For a [shared registration](PUBLISHER.md), confirm **Readiness → Built in** and no ID fields. In an authorized pilot directory verify the pre-approval experience, the scoped IT request and the consent screen in **Set up my organization**. Only an authorized administrator should approve. Verify the expected enterprise app, permissions and user assignment in Entra. Then sign in separately as an analyst. Verify denial and revocation in a dedicated test environment without disturbing production grants. Repeat in a second authorized organization.
- [ ] For an organization-owned build, confirm that the [desktop registration and delegated consent](ADMIN.md#configure-windows-sign-in) already exist. If prompted, enter the two IDs locally. If these are missing, use the [internal request](ADMIN.md#request-for-it).
- [ ] Choose one authorized test device or account. Find one event in a table you can independently read in Defender, preferably within the past 24 hours. Record its UTC time, action and target in your approved internal notes.
- [ ] For the history test, check that the same table and target have known activity in each period below. Confirm the existing source, permitted date range and any workspace query costs. You can finish the sign-in test even if older history is unavailable.

## Verify Windows sign-in

1. Open **New collection → Windows sign-in**. Enter the two public IDs if prompted. Leave **Include Graph alert details and linked incidents** off. Choose **Continue with Windows**. Complete any Microsoft prompts yourself.
2. Confirm that **Choose what to collect** appears and **Signed in as** shows the intended account. Verify you used the approved directory. This establishes sign-in only.
3. For this limited access test, enter just the approved target under **Devices** or **User accounts**. Choose **Last 24 hours**, clear **Include alert evidence**, and select only the known table under **Activity tables**. This deliberately excludes the remaining activity. Select **Check sources**.
4. Confirm the scope, then **Start collection**. Check **Coverage**. Find the known event and compare its UTC time, target and action with the independent source. This verifies read access for that table and target.
5. Use **Help & about → Disconnect**. Reopen **New collection**, select **Choose a different work account** and open the Microsoft account picker. Cancel the picker and confirm that your investigation remains intact. Reconnect with the approved account.

If approval is requested or access is denied, record which step stopped. Review the [setup guide](ADMIN.md) before continuing. Use only normal Microsoft sign-in prompts.

## Verify incomplete collection recovery

For 0.8.0 and later, follow the [recovery guide](RECOVERY.md). Use existing throttled cases or an approved test transport. Do not exhaust production quotas to induce a rate limit.

1. Keep the original case. Reopen a previously throttled case on the same Windows profile. Check the initial saved count, unresolved intervals, a bookmark or note and one original record hash.
2. Keep the queued case open. If an older case has no queue entry, choose **Connect and retry gaps** or **Retry gaps** in **Coverage**. Confirm the saved count, local retry time and countdown. While connected, check that the status changes to collection when eligible and that the open timeline refreshes after the recovery pass without a manual reload. Separately test pause, resume and restart using the original Microsoft account, directory, registration and sign-in method.
3. Confirm the original record hash and note still match. Verify the process count stays unchanged if that table was complete. Inspect every required table for failed, unqueried and empty intervals. Missing access and expired history must remain visible.
4. Inspect **Coverage → Collection completeness**. If a rate limit occurred, check **Graph recovery** for the tables, UTC ranges, deferrals, retries and outcomes. Compare known events in at least two tables. A zero count is acceptable where the source itself has no matching records.

### Local recovery checks through 0.8.4

- Three consecutive simulated Graph limits on Network resulted in four collection passes and one final check. The Process events transferred once. File remained deferred until eligible. All three tables matched.
- Recovery tests cover two rate limits during a post-repair count, a rate limit during an event read, encrypted restart, duplicate multiplicity, annotations and fresh checks after adding rows. Fewer records, replacement records, malformed counts, changing responses and HTTP 403 remained incomplete. A mixed archive and Graph fixture kept each provider within its own range.
- The desktop UI simulation checked the pass numbers, rate-limit history, automatic update, category counts and expandable per-table results. The Windows case test checked the saved status and both HTML reports.

- A seven-day simulation recovered 187,000 synthetic records across 13 tables after four service limits. The test checked for early requests, duplicate transfers, oversized parent requests and missing intervals. It used a simulated clock and a fresh client on each retry. To repeat it in PowerShell, set `$env:TD_LARGE_RECOVERY='1'` and run `go test ./internal/defender -run TestMixedWindowRecovery -count=1 -v`.
- A Windows test used encrypted local checkpoints to update an open timeline twice. It verified that bookmarks, notes, findings and saved searches survived, an active export deferred a refresh, and a changed evidence record blocked replacement. A browser test with simulated desktop responses checked the countdown, pending categories and automatic refresh in Coverage and Timeline.

- The Go tests simulate 15-minute, two-hour and 24-hour limits, throttling during source review and on the final interval, missing retry headers, authentication expiry, temporary transport failure, changed daily counts, busy-table subdivision and separate incident recovery.
- The Windows tests exercise encrypted checkpoint reload after a simulated interruption, tamper rejection, scope locking, queue controls and scheduled recovery. One test reads synthetic Azure Storage records and Event Hubs batches from a temporary folder and verifies that mixed organizations and malformed records cannot replace a good snapshot.
- A simulated 180-day collection completed all 351 intervals across 13 tables. The test advanced a simulated clock through three service delays, verified that no request ran early and checked that no completed interval ran twice. Real history depends on permissions and retention.
- The tests introduced in 0.8.1 exit a child process after writing an encrypted interval and before updating the queue index. The parent checks the saved event, gap, retry time, lock cleanup and absence of duplicate rows. Other tests cover incomplete responses, service-directed delays through source review, unrelated work behind a busy case and independent cancellation of local outputs.
- Still pending in an approved environment are actual Microsoft sign-in, tenant retention, live Graph and optional archive results, post-reboot recovery, managed-laptop policy and delivery from an organization's existing Azure destination. Synthetic results cannot establish any of these.

## Verify 180 days without file transfers

1. Open **Readiness → Check 180-day history** for the same target and table. Select **Automatic** for the available Graph history, or select the approved workspace for older history. No stream or Sentinel workspace is required for **Automatic**. If using a specific workspace, set **Start workspace history** to the confirmed handoff for this table. For other day counts, select **Choose the boundary**.
2. Choose **Check sources**. Expand the table under **Observed history by table**. Record the exact UTC boundaries, source and counts shown for each period. Independently check the same target and table in the authorized Defender or workspace interface. Use the same inclusive start and exclusive end. Keep identifiers, counts and timestamps in your internal record.

   | Period | What to compare |
   | --- | --- |
   | Most recent 30 days | Known recent event and total matches |
   | Days 31–90 | Known mid-range event, totals and continuity across the first boundary |
   | Days 91–180 | Totals, continuity across the second boundary and a known event near day 180 |

3. Choose **Start collection**. In **Coverage**, inspect incomplete windows, missed targets and duplicate records. Compare retrieved events against the independent results, including events on both sides of each source change. Investigate any count difference, including delayed ingestion.
4. Record a separate outcome for each period. A successful request for 180 days proves only that the request ran. If the oldest known activity is 110 days old, the remaining 70 days are unverified. Repeat for other approved targets and tables before extending the claim.

If a period failed, **Collect available intervals** leaves a gap. Confirm the dates remain visible in **Coverage**. After access is restored, choose **Retry gaps** and compare the new coverage. If no period succeeded, check that **Start collection** stays disabled. Avoid changing access settings just to simulate a failure.

## Verify different access ranges

1. Repeat the check for each participating analyst and table. Use **Choose number of days** to test the expected limit and, where authorized, dates on either side. Preserve the original results in approved internal storage.
2. Record the oldest matching event, empty time ranges and any failed checks separately. An accepted query can return fewer days than requested. An explicit time-range error can cause additional checks for smaller intervals.
3. Review the automatic result in **Coverage → Collection completeness**. Investigate each **Different** and **Unavailable** result. Review partial UTC days at the edges. Check actual event identities and counts independently in Defender. Matching daily counts cannot establish that the same records were returned.
4. Save the encrypted case, reopen it and check that the comparison survived. Collect new activity and confirm that the new check covers the new interval.

## Optional workflow checks

- To check **recovery**, pause after several successful windows. Open the latest encrypted snapshot in **Investigations**, [reconnect with the original sign-in](REFERENCE.md#reconnecting-to-a-case) and choose **Resume collection**. Verify the final counts against the source.
- To check **alert links**, connect with the approved optional permissions and compare a known alert and incident ID with Defender. Check that nearby activity is presented separately.
- To check **updates while the app is open**, enable daily collection for a recent completed case. Keep it open, connected and idle through the next scheduled update. Verify that the end time advances, a snapshot is saved and notes and bookmarks remain. Disconnect and confirm that daily updates stop.

## Verify a Windows schedule

1. Follow the [schedule setup](HISTORY.md#let-windows-update-a-separate-copy) with an authorized pilot case. Confirm the task in Windows Task Scheduler belongs to the expected user and uses the approved executable.
2. Close the app, leave Windows signed in and check after the chosen local time. Confirm no Microsoft prompt appeared, the end time advanced and **Open latest** shows expected activity. Verify the original case was unchanged.
3. Reconnect with the same account, choose **Disconnect** and confirm the schedule is paused. Choose **Stop and keep case**. Check that the Windows task is gone and the case still opens.
4. On a permitted test PC, complete the [managed upgrade and recovery checks](ADMIN.md#verify-a-managed-installation-or-upgrade) before wider deployment.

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
Daily source comparison        matched / differences / unavailable / untested
Closed-app scheduled run       passed / blocked / untested
Signed install and upgrade     passed / blocked / untested
Step that stopped, if any
Sanitized error code, if any
```

A passing run applies only to the tested tenant, data sources, tables and dates. It cannot establish parity with every event visible in the Defender portal.

## Validate the hunting workspace

1. Open the same recovered case on the original Windows profile. Check **Threat Hunting → Guided hunts** against Coverage. Confirm network links only for events with matching stable process identifiers. Check at least one file or network record that was absent before recovery.
2. Compare a known local indicator with an authorized Defender record. Verify its field, time and source. Mark one finding expected, save the encrypted case, reopen it and restore the finding.
3. If permitted, use **Expert KQL** on a selected table for one hour. Review the generated target filter. Compare the count with the same query and dates in Microsoft. Confirm that the result leaves the case event count unchanged.
4. For a Windows schedule, observe the next update, the new finding count and the message on reopening. Verify scheduled access with the approved account. Do not assume the test account has access to all sources.

## What was tested offline

The tests introduced in 0.7.1 cover process-only recovery into guided hunts, stable process links, local rule evidence, source attribution, indicator near misses, CSV safety, saved review decisions, comparable network baselines, repeat notifications and simulated Graph responses for the query editor. The [hunting guide](HUNTING-ROADMAP.md) lists the rule thresholds and limits.

The 0.8.1 portable EXE matched the GitHub download byte for byte. The Windows UI test used its native file dialogs to import eight synthetic records and export one filtered network event. After closing the app and starting a new process, reopening the encrypted case restored its bookmark and note. The decompressed export matched the original network record exactly.

In 0.8.2 the [offline checks](OFFLINE.md) run inside the packaged application. A separate interactive Windows run covered category navigation, canceled import, saving and reopening the encrypted case, inspecting the scheduled task and alert, and exporting the whole case with a filter active. All eight exported records and six file checksums were verified independently. Automated UI tests covered the keyboard disclosure, failed and skipped checks, clipboard fallback and recovery after a recheck. These results do not establish human usability, a full screen-reader assessment or live Microsoft access.

The final 0.8.2 executable also reopened the 0.8.1 case with its original bookmark and note. The Windows accessibility tree exposed distinct names for each of the four guided hunts and three report buttons. Its evidence ZIP identified the exporting app as 0.8.2. The earlier instrumented desktop checks used fixture paths in place of file dialogs. Separate browser tests simulated the sign-in and recovery screens.

The following checks used synthetic data on a Windows x64 development machine. They establish local behavior only.

| Check | Observed result |
| --- | --- |
| Import and investigation | CSV, TSV, JSONL and NDJSON passed in plain and gzip form with UTF-8 and both UTF-16 byte orders with a byte order mark. An eight-event desktop case showed all seven categories. Reopening a damaged copy preserved the active case and unsaved edits. |
| Event evidence | Recognized OneCyber subtypes and nested fields retained their source paths. The tests checked process links, commands, task actions, script fragments and all seven supported indicator types. Unrecognized subtypes remain visible under Other. |
| Partial data | An incomplete alert refresh preserved known local facts. An incident reassignment did not inherit the previous incident title. CSV reimport preserved displayed task and command summaries without inventing a task definition or script block. |
| Exports | Plain and compressed JSONL matched the source records. An independent check verified all eight record hashes, the source file hash and all six checksums in the evidence archive. Summary CSV, indicator CSV, coverage JSON and both HTML reports were checked separately. |
| Variable hunting limits | All 180 integer limits from 1 through 180 days passed twice. One set held access fixed during collection. The second moved the cutoff before transfer and again before comparison. Each simulation checked the available events, reopened an encrypted case, retried after restoring access and accounted for all 180 saved observations without duplicates. Unavailable periods stayed distinct from count differences. |
| Moving cutoff in earlier builds | A simulated seven-day window became partly unavailable before the count or between the count and download. Both runs kept the two accessible events. Retrying only the gap recovered the other two. A separate comparison kept two matches and reported the older saved event as unavailable. These tests use synthetic data. |
| Simultaneous table checks | Two simulated users each checked six tables with different limits, including an empty table and a denied table. A five-minute delay and ten seconds of clock drift left all expected daily observations visible. |
| 180-day recovery | An event per day was recovered across 27 download windows. With 90 days temporarily denied, retry filled only the gap and the reopened case had 180 events and zero duplicates. An empty older period stayed empty. |
| Daily comparison | Two offsetting daily differences were identified despite matching overall totals. Source errors were reported separately. |
| Reconnecting in earlier builds | Synthetic Windows and browser identities exercised the original method, directory and account checks. A mismatched account could still read saved events. The app blocked updates, schedule creation and comparison. |
| Windows schedule | A real clock trigger launched the test binary as the signed-in user. The separate process added one synthetic event to an encrypted copy, preserved the original and kept the notes. Stopping the schedule removed the task and left the copy readable. Separate tests repaired stale status after an interrupted save and rejected changed targets. |
| Managed package | Windows SDK packed and unpacked two version fixtures using the same current binaries. Hashes, version ordering, publisher changes and clean extraction were checked. With simulated installation and signature metadata, the check detected a wrong MSIX digest and independent changes to each installed executable. No package was signed or installed. |
| Two million events | The 0.8.2 run took 128.05 seconds. The first page and histogram took 1.15 seconds, encrypted save 5.76 seconds and reopen 55.14 seconds. Rebuilding the hunt index, checking final pages and opening a chain took 18.36 seconds. The encrypted case was about 114 MiB. Timings vary with hardware, system load and event size. |

### Repeat the offline checks

Run `./scripts/Build.ps1` on a Windows build checkout for the portable package, frontend tests, simulated Entra setup checks, Go suite and static checks. Run `go test -count=1 ./...` to repeat the ordinary Go tests. Store policy, Task Scheduler and the two-million-event workload each need a separate test configuration. The [Store rehearsal](STORE.md) checks the package without submitting an app.

On Windows, run `go test -count=1 -run '^TestSimulatedHistoryRoundTrip$' ./internal/defender` for the 360 history scenarios plus denied and empty sources. The test uses simulated service responses and local encrypted case files.

To verify Task Scheduler on a permitted interactive Windows test machine, run the following from a build checkout in a new PowerShell session. Stay signed in. This opt-in test creates a temporary visible task for one occurrence under the current user. It runs the Go test binary against a disposable case without contacting Microsoft or opening the app's case library. It checks that the task is removed and the case is still readable before clearing the fixture.

```powershell
$env:TD_VALIDATE_TASK = '1'
$env:TD_TEST_SCHEDULE = '1'
try {
    go test -ldflags="-H=windowsgui" -run '^TestWindows(ScheduleDefinition|TaskRoundTrip)$' -count=1 -v -timeout=2m .
} finally {
    Remove-Item Env:TD_VALIDATE_TASK, Env:TD_TEST_SCHEDULE
}
```

The scale test uses small records over 180 days. It includes the parser, in-memory database, paging, notes, bookmark, encrypted case recovery, whole-case hunting and an activity chain. It excludes network, rendering and service limits. Larger records or two cases open during replacement can require much more memory. To repeat, use a Windows build checkout with enough free memory and disk space.

```powershell
$env:TIMELINE_SCALE_TEST = '1'
try {
    go test ./internal/timeline -count=1 -timeout 40m -run '^TestLargeInvestigation$' -v
} finally {
    Remove-Item Env:TIMELINE_SCALE_TEST
}
```

[Back to the user guide](../README.md) · [Admin setup](ADMIN.md) · [Coverage details](REFERENCE.md#what-coverage-means)
