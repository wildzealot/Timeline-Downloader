# Test Timeline Downloader 0.8.4 on a work laptop

**Use only if your organization permits the unsigned Windows x64 app and the local checklist.** Stay signed out of the app. Use the included sample only. Skip **New collection**, **Connect** and **Check 180-day history**.

1. **Get the checklist.** [Download the checklist ZIP](https://raw.githubusercontent.com/wildzealot/Timeline-Downloader/main/docs/pilot/Timeline-Downloader-0.8.4-Checklist.zip). Choose **Extract All**. Open `Checklist.html` in your browser. The other file is a sample with eight fictional events.
2. **Open 0.8.4.** Already have an approved copy? Use it. Otherwise, [download the Windows app ZIP](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.8.4/Timeline-Downloader-windows-x64.zip) and choose **Extract All**. You can use **Check app ZIP or EXE** in the checklist to compare the app download with the [published checksums](https://github.com/wildzealot/Timeline-Downloader/releases/download/v0.8.4/SHA256SUMS.txt) locally. If permitted, open `Timeline-Downloader.exe` normally.
3. **Run the checks.** Select **Readiness → Offline checks**. The app automatically tests import and coverage, evidence and hunting, encrypted case storage, filtered export and cleanup. Choose **Copy offline results** and paste into the checklist. If copying is unavailable, enter the five outcomes by hand.
4. **Check the missing categories.** After **5 of 5 passed**, expand **Try the sample investigation**. Save any open work first. Choose **Import files** and select the checklist’s `timeline.jsonl`. In **Coverage**, expect **2 Process** events and **1 each** for Network, File, Sign-in, Registry, Other and Alert. Record what happened, even if you see only Process. The remaining tasks are optional.
5. **Send the result internally.** Select **Save report (.txt)** or **Copy report**. Review it and share just the report with the requester using an approved work channel. Failed and skipped checks are useful too. Nothing is uploaded automatically.

### If something blocks you

- **Windows warning, access error or file mismatch** — Stop. Leave protections in place. If the checklist is available, select the closest reason in step 1 and save the report. Ask IT to review the [release](https://github.com/wildzealot/Timeline-Downloader/releases/tag/v0.8.4).
- **Checklist unavailable** — If the app itself is approved, send only **Copy offline results** plus whether all seven categories appeared in the [sample](../OFFLINE.md#try-the-workflow-yourself). If the app is blocked too, report “0.8.4 stopped at download, extraction or launch” with the relevant stage and generic warning. Omit names, paths, screenshots, case files and work data.

This checks offline behavior only. Microsoft sign-in, live Defender collection, throttling recovery and historical coverage need separate authorized testing.

For an older approved copy, use the matching [0.8.3 checklist ZIP](https://raw.githubusercontent.com/wildzealot/Timeline-Downloader/12c08b26e12ca61222ab3d9394188b31a80ab426/docs/pilot/Timeline-Downloader-0.8.3-Checklist.zip) or [0.8.2 checklist ZIP](https://raw.githubusercontent.com/wildzealot/Timeline-Downloader/47c474296a9318896bec148a4f0587816eecd174/docs/pilot/Timeline-Downloader-0.8.2-Checklist.zip).

[What each check proves](../OFFLINE.md) · [Review the checklist source](Checklist.html) · [Back to the project](../../README.md)
