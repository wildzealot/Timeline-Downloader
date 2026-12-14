[Timeline Downloader](../README.md) / [Store submission](STORE.md)

# Microsoft Store listing draft

Review each section in Partner Center. Match the published title to the reserved name. Confirm pricing, category, contact information, markets and ratings before submitting.

| Field | Suggested value |
| --- | --- |
| Name | Timeline Downloader |
| Price | Free |
| Language | English (United States) |
| Category | Utilities & tools |
| Platform | Windows desktop x64 with Microsoft Edge WebView2 Runtime |
| Website | [Project and user guide](https://github.com/wildzealot/Timeline-Downloader) |
| Support | [Project issues](https://github.com/wildzealot/Timeline-Downloader/issues) |
| Privacy | [Privacy policy](https://github.com/wildzealot/Timeline-Downloader/blob/main/docs/PRIVACY.md) |

## Short description

Investigate Microsoft Defender activity on a timeline. Trace processes, inspect alerts and save cases locally.

## Description

Start with an alert and see what happened before and after it. Follow a process to its parent, read the arguments of a scheduled task or inspect a PowerShell script block. Open the underlying record to see what the source captured and where information is missing.

Explore 2,184 sample events without signing in. Open your own JSON Lines, CSV or TSV files, or connect to Microsoft services with an authorized work account. Combine related activity, bookmark events and save your notes in a case protected by your Windows profile.

Live collection requires access to the relevant Microsoft services, an approved Microsoft Entra application registration and appropriate permissions. You can request up to 180 days of history. Actual coverage depends on the sources, licensing, retention and access available to your organization.

Reports and exported evidence are unencrypted. Store them securely. Timeline Downloader is an independent open-source project. Microsoft does not develop or endorse it.

## Features

- Search activity by device, account, file or command line.
- Follow linked alerts and incidents and examine surrounding activity.
- Check a task's name, executable, arguments and working directory when recorded.
- Read script fragments alongside the assembled text and original records.
- Review gaps, duplicates and source errors before sharing a report.
- Reopen encrypted cases and export selected events or a full evidence package.

## Desktop screenshots

Use [current screenshots](https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/msix/screenshots-and-images) with synthetic sample data. Verify the title matches the reserved name. Suggested order and captions follow.

| Image | Caption |
| --- | --- |
| 01-process.png | Follow a process to its parent and compare command lines with nearby activity. |
| 02-scheduled-task.png | See the task name, executable, arguments and working directory when the record includes them. |
| 03-script-block.png | Read a PowerShell script block assembled from two recorded fragments. |
| 04-fields.png | Search a selected event's fields and check the original script path and fragment numbers. |

## Certification notes for Microsoft

Launch Timeline Downloader on a Windows x64 PC with WebView2. The sample is available without credentials or network access. To restore it, select **Help & about → Open sample data**.

1. On **Timeline**, select the newest process, **msedge.exe**, and choose **View parent event**. Return to the original event.
2. Press **Ctrl+F**, search for **scheduled task created** and open **Inventory report**. Check the task's configured action. The next sample row shows how missing fields are labeled.
3. Replace the search with **PowerShell script block**. Select a fragment, check both source references, then compare **Fields** and **Raw JSON**.
4. Clear filters. Under **Alerts & incidents → By incident**, select incident **2048** and review the two linked alerts. Save and reopen a sample case under **Investigations**.
5. Open **Readiness → Offline checks**. Confirm all five checks pass, expand the results and choose **Recheck PC**. The optional live connector requires a permitted Microsoft work account, the appropriate service licenses, an approved application registration and delegated read access. The offline sample requires none of these. Any additional testing access requested by Microsoft should be arranged through an authorized test environment.

## Restricted capability explanation

The package declares **runFullTrust** for a classic Windows desktop application running at the signed-in user's normal integrity level. The Go desktop host uses WebView2, opens user-selected files, protects saved investigations with Windows data protection and launches a packaged .NET helper for Microsoft sign-in through the Windows account broker. Users can opt in to daily collection with Windows Task Scheduler under their own account and stop it from Investigations. These functions use desktop APIs. No administrator elevation is requested.

## Publisher checks

Confirm the [submission options](https://learn.microsoft.com/en-us/windows/apps/publish/publish-your-app/msix/manage-submission-options) and reviewer instructions after testing the installed package. Keep customer records and personal or production credentials out of all listing content and screenshots. Supply any necessary test access only through an approved private channel.
