[Timeline Downloader](../README.md) / Privacy

# Privacy policy

Opening **Readiness** runs the offline checks with eight built-in synthetic records. It uses a temporary folder under the local collection library, then checks removal. The app reports a cleanup failure if it cannot remove that folder. **Copy offline results** puts the version and check outcomes on the Windows clipboard. The app does not transmit this summary. File pickers can remember selected folders for the app session. Windows may also keep its own recent-file history.

Starting in 0.8.0, the app saves queue metadata, retry deadlines, verified intervals and unfinished scheduled work in the Windows user's encrypted collection library. File names can reveal when work started. Pause and lock files contain no event data. Dismissing a queue entry keeps its case. Delete the snapshot separately in Investigations when your retention policy permits.

Optional folder monitoring reads Defender stream files under a folder chosen in the Windows dialog and saves an encrypted copy. The path selection lasts for the app session. The saved case includes relative file names and the organization identifier. Stopping the monitor leaves both the original files and saved case in place.

Timeline Downloader is a Windows investigation tool maintained by [wildzealot](https://github.com/wildzealot). Use it only for data and systems that you are authorized to investigate.

## What stays on your PC

Threat Hunting reads local evidence, including the pasted lists and CSV feeds you choose to add. It never looks up indicators online. The encrypted case can contain these indicators, feed filenames, assessments, review decisions and the last completed expert query with its result. Match exports are ordinary CSV files. Protect these exports like the original evidence.

Scheduled hunt notifications appear inside the app. WebView2 stores the generated schedule reference, cumulative notice count, time and state of the last notice to avoid repeating it. The notification marker omits event details, account names and indicator values.

The sample uses synthetic records. Opening a local file or searching a case processes the records on the PC. The application has no developer-operated collection server, analytics service or telemetry upload. It does not send investigations to the project maintainer, GitHub or SignPath.

During a live investigation, records can contain account and device names, addresses, process details, file paths, alert evidence and other sensitive information. The working database runs in memory. Saved cases, live checkpoints and schedule settings use encryption tied to the Windows profile. The app keeps display preferences and optionally the public application and directory identifiers in local WebView2 storage.

New live cases keep a hashed reference to the Microsoft account, directory and application in encrypted case data. Windows schedules also keep this reference in their encrypted settings. This check also applies to new browser cases. This lets the app check the sign-in before resuming a case. The reference cannot sign you in. The app leaves it out of reports, event exports and the support message.

**Treat exports as sensitive.** Reports, CSV, JSON, evidence ZIPs and clipboard content are unencrypted. Your choice of storage location, backups, sync tools and sharing settings affects who can read them.

## When the app contacts Microsoft

- In a build with a shared registration, the public application ID is built in. Microsoft identifies the directory during work-account sign-in. Each organization controls consent. The app uses the resolved directory for the connected session, case checks and Windows schedules. Saved registration IDs from other builds are ignored. The publisher does not receive customer investigation data through this registration.

- Guided setup works locally. The help links open Microsoft Entra or the project guide on GitHub without case data. Pasting labeled IDs requires your action. **Copy request for IT** excludes account names, IDs and case data. **Copy both IDs** places the two public identifiers on the clipboard. Neither action sends a message.
- **Set up my organization → Review in Microsoft** opens Microsoft's admin consent page in the default browser. The request includes the built-in public application ID, selected delegated Graph permissions, a local return address and a random value for matching the response. Microsoft determines the administrator's authority. An approval can create the enterprise application and grant permissions across that organization. The app waits up to ten minutes on a local loopback port. It returns a review status to the interface and discards the response. Analyst sign-in is separate. Closing this screen cannot revoke an approval.
- The optional administrator script runs separately from the desktop application. It uses the administrator's interactive Azure CLI account to check the selected directory and existing app name. When explicitly requested, it creates and checks the desktop registration and enterprise application. Directory audit records may be retained by Microsoft and your organization.

- Starting a connection uses Windows sign-in or the browser option you choose. Microsoft handles authentication. The app does not ask you to provide a password, a session cookie or a bearer token.
- Source checks, collection, retries, updates and daily comparisons send the selected targets, tables, dates and query filters to Microsoft services. Optional alert and incident lookups use their identifiers. Choosing a workspace can send a query and workspace identifier to the selected Microsoft service.
- **Expert KQL → Run on Microsoft Graph** sends the displayed query, including any values you entered, plus its time range to Microsoft Graph. Reviewing a query is local.
- A Windows schedule is optional. It continues requesting new activity under the same account while the desktop app is closed and you remain signed in to Windows. The Windows task exposes a generated reference and the program location. It keeps a separate encrypted case. Use **Investigations → Stop schedule → Stop and keep case** to end it.
- Your organization and Microsoft may retain sign-in and query logs under their policies. Windows, WebView2 and certificate verification can independently contact Microsoft or certificate providers. Review the [Microsoft privacy statement](https://www.microsoft.com/en-us/privacy/privacystatement) and your organization's policies.

## Retention and removal

1. Stop any Windows schedules before moving, upgrading or removing the app. Save and verify any copies required by your organization.
2. Use **Disconnect** to end the application connection. This leaves Windows and browser sign-ins under Microsoft control. Clear remembered IDs in **Display & privacy**.
3. Manage snapshots under **Investigations**. The portable app stores snapshots and schedules in `%LOCALAPPDATA%\Timeline Downloader\Collections`. Saved cases and exports remain where you chose to save them. Follow your retention requirements. The 180-day query limit does not delete local records.
4. Close the portable program and remove its executable and extracted distribution files to uninstall. The helper cache under `%LOCALAPPDATA%\Timeline Downloader\SignIn` may remain. Review any local storage, including WebView2 settings, separately. Use your organization's deployment channel to remove an installed managed package. Before removing a Store installation, stop any schedules and preserve required cases outside app storage. Uninstall from Windows Settings under Apps.

## Releases and support

Visiting the repository, getting a release or opening an issue is subject to the [GitHub privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement). Microsoft handles Store installation, updates and account information as described in the [Microsoft Privacy Statement](https://privacy.microsoft.com/privacystatement). Store submission uses program files and public product metadata.

For questions, use the [project issues page](https://github.com/wildzealot/Timeline-Downloader/issues). Submit only a sanitized description. Keep investigation records, screenshots of real data, internal identifiers, secrets and personal details out of public issues.
