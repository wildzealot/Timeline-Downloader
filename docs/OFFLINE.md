[Timeline Downloader](../README.md) / Offline walkthrough

# Check the app without a work account

Use an approved Windows x64 PC with WebView2. The GitHub application and sign-in helper are unsigned. Follow your organization's software policy if Windows prevents launch.

For a work laptop, [use the 0.8.2 checklist and report](pilot/README.md). It includes the sample below. Paste the five outcomes or record where you stopped. Share only the resulting text through an approved internal channel.

## Start with the automatic checks

1. Open **Readiness**. Expand **Offline checks**. The app uses its own copy of eight synthetic events. Your current investigation stays open.
2. Look for **5 of 5 passed**. A failed row gives a suggested next step. A skipped row means an earlier check prevented that step from running. After resolving the issue, choose **Recheck PC**.
3. **Copy offline results** copies the app version and outcomes only. If the clipboard is unavailable, the panel shows selectable text. Nothing is sent.

| Check | What a pass establishes |
| --- | --- |
| Import and coverage | All eight original records survived import, covering seven categories. |
| Evidence and hunting | A connection linked to its process, a task retained its action, and a network hunt and an alert returned the expected results. |
| Encrypted case storage | A separate case reopened under the current Windows profile with the expected record, bookmark and note. |
| Filtered export | The compressed export contained exactly the original network record. |
| Temporary files | The temporary test directory was removed. |

These checks cannot establish Microsoft sign-in, tenant access, retention, code signing or approval to use a managed laptop.

## Try the workflow yourself

Save your current investigation first. Download the [eight-event sample](https://raw.githubusercontent.com/wildzealot/Timeline-Downloader/v0.8.2/docs/sample/timeline.jsonl) as `timeline.jsonl`. If the browser shows the records as text, use **Save as**. Choose a dedicated test folder for the sample and your outputs.

1. Choose **Import files**, select the sample and review **Coverage**. Expect two Process events and one event in each of Network, File, Sign-in, Registry, Other and Alert.
2. Choose **Network**. Find the address, port and initiating program. Follow the initiating event and compare its process ID.
3. Open **Threat Hunting → Guided hunts → Scheduled task changes**. Choose **Open hunt**. Identify the task, executable and argument. Return to **Timeline → Coverage → Other** and bookmark the task.
4. Add a short fictional note, choose **Save case** and save a new `.tdcase` file. Use **Investigations → Open case** under the same Windows profile. Confirm the bookmark and note are still present.
5. Select **Network** again. **Export** should offer one filtered event and warn about seven excluded events. **Reports → Evidence package → ZIP** should contain all eight records, even with the filter active. Reports and exports are unencrypted.

<details>
<summary>Check your findings</summary>

- Record 2 connects to `192.0.2.9` on port `443`. Its initiating process is `report.exe`, PID 462, in record 1.
- Record 4 contains the task **Daily report** with action `summary.exe --daily`.
- The alert in record 7 is **Example alert**. Its presence shows that the file contains alert evidence. No live incident lookup is involved.

</details>

## Record an analyst trial

For a usability trial, ask the participant to try the tasks without revealing the expected results. Record which tasks they completed independently, where they needed help and any label they misinterpreted. A successful automated check cannot establish whether the workflow was clear to a person.

| Task | Independent, assisted or blocked | First point of confusion |
| --- | --- | --- |
| Explain the seven category counts | | |
| Follow the connection to its process | | |
| Find the scheduled task action | | |
| Recover the saved bookmark and note | | |
| Distinguish a filtered export from the complete evidence package | | |

Keep feedback free of real events, usernames, organization names, device details and local paths.

## Repeat the package check from a release checkout

On Windows with PowerShell 7, after approving the downloaded binary and verifying its [checksum](CODE_SIGNING.md), run the following from the source directory.

```powershell
./scripts/Test-Offline.ps1 -Executable .\release\Timeline-Downloader.exe
```

The script runs the compiled EXE with `--check-offline`, checks its exit status and five results, and verifies that the isolated collection folder is empty afterward. It runs automatically during builds and before publishing the portable package. It does not automate the visual interface or contact Microsoft.

[Live checks for authorized environments](VALIDATION.md) · [Troubleshooting](../README.md#troubleshooting)
