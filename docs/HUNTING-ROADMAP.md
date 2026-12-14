[Timeline Downloader](../README.md) / Threat Hunting

# Investigate a case with Threat Hunting

Open **Threat Hunting** after collecting, importing or reopening a case. Local analysis runs automatically, including after recovered intervals are added. It uses the entire case even when Timeline has an active filter. A finding is a reason to investigate. A quiet list can mean the required data was unavailable.

## Try it with the built-in sample

1. Choose **Findings → New task action changed**. Open the two numbered events and compare the arguments in **Event details**. Return through **Threat Hunting**.
2. Open **Indicators** and paste `portal.example.test`. Choose **Add and match**, then open event **#808**.
3. Choose **Trace activity**. Follow the recorded process link to **#807**. Select **Connections** to restrict the network view to that process.
4. Mark a finding **Expected**. Switch the status filter to **Expected** and restore it. **Save case** keeps review decisions and indicators in the encrypted case.

## Start with coverage

If a saved live case contains only Process, open **Coverage**. Choose **Connect and retry gaps** or **Retry gaps** when offered. Use the original account, sign-in method and Windows profile. Verified intervals stay in place while the collector retries missing ones. The app waits through temporary rate limits and can be paused. A table never selected for collection needs a new collection. A file import contains only the records in the supplied files.

After recovery, compare the categories, UTC dates, targets and unresolved intervals against the authorized source. [Live recovery checklist](VALIDATION.md#verify-incomplete-collection-recovery)

## 1. Guided hunts

Open **Guided hunts**. Review the required tables and fields, the dates actually observed, affected device count, example devices and source gaps. Open a hunt to filter its results and inspect any numbered event.

| Hunt | Check |
| --- | --- |
| Process ancestry | Inspect the image, parent and verified links. Select **Connections** for a single process. |
| Scheduled task changes | Open the task name and action, then inspect the complete command, script and run-as account where recorded. |
| Sign-in activity | Review explicit outcomes, device, account and available sign-in details. Missing outcomes remain unknown. |
| Process connections | Review destinations and follow verified initiating processes. Missing stable identifiers can prevent a link even when connection records exist. |

## 2. Bulk indicator matching

Paste one entry per line or use **Open CSV**. Accepted values include IPv4, IPv6, fully qualified hostnames, HTTP(S) URLs and hexadecimal MD5, SHA1 and SHA256 file hashes. Use ASCII or punycode hostnames. Each upload can contain up to 2 MiB. A case can hold 10,000 source entries.

The matcher checks typed fields in every category. It canonicalizes addresses and hostnames, normalizes default URL ports, preserves path and query case and compares complete values. It can match the host of a URL. It ignores substrings in descriptions, the evidence integrity digest and exact repeats within a category.

Check the rejected entry count and line explanations. Use **Sources** to inspect the original value and provenance. **Export all matches** writes a plain CSV with a row for each match and source, including the event ID, time, field, device and account. Protect this file like the original evidence.

## 3. Automatic behavior rules

| Rule | Required observation |
| --- | --- |
| SIGNIN-01 v1 | Three failures followed by a success for the same known account and device within ten minutes. |
| TASK-01 v1 | A new named task has a different recorded action on the same device within 24 hours. |
| PARENT-01 v1 | Two launches of the same image name on one device have different recorded parent names within 24 hours. This can be routine. |

A repeated record cannot create a new sequence. Missing records can hide an intervening action. Compare timestamps, command lines and change records before deciding.

## 4. Priority and analyst review

Priority is a triage score. High starts at 70, medium at 40. **Why this priority** shows the factors. Defender severity contributes to alert priority. Exact indicator type and local assessments affect match priority. Multiple event sources add 10 points. Confidence describes the strength of the match, independently of intent.

Alerts group by alert ID. Indicator hits group by value and device. Numbered evidence buttons show up to 25 supporting records per finding. Use **Indicators** or **Alerts & incidents** for larger groups. Choose **Investigate**, **Mark expected** or **Restore finding**. Save the case to keep your changes. A new rule version can produce a new review decision.

## 5. ATT&CK references

Microsoft-supplied alert techniques carry the **Microsoft** label. Local rules reference a reviewed subset of [Enterprise ATT&CK v19.2](https://attack.mitre.org/resources/versions/). The task rule points to [T1053.005 Scheduled Task](https://attack.mitre.org/techniques/T1053/005/). A sign-in sequence can prompt review of [T1078 Valid Accounts](https://attack.mitre.org/techniques/T1078/). Neither mapping establishes malicious intent. Other rules omit technique IDs when the observation is too general.

## 6. Activity chains

Choose **Trace activity** in Event details, Findings or a guided hunt. Solid lines mark recorded process or alert links. Process links require a stable ID and matching device, an unambiguous process record, consistent available PID and image, and compatible timestamps. Reused numeric PIDs cannot establish a link.

Dashed rows show context. The same device and account within 15 minutes is a candidate association. Other activity within one minute on the same device is labeled **Time only**. Context never creates the next link in a chain. Missing sources can leave a chain incomplete.

## 7. Network baseline

NET-01 v1 uses the latest eight complete UTC days ending at the case's last midnight. The network table must have continuous verified windows from one provider. A device needs at least five observations on each of the preceding seven days and activity on the comparison day. Imports cannot establish continuous collection.

The rule compares daily counts and destinations. It flags volume at least twice the historical mean and at least three standard deviations above it, or five or more contacts with a destination absent during the seven reference days. The finding includes the counts, comparison day and example evidence. The workspace explains unavailable baselines.

## 8. Scheduled hunts and notices

Choose **Schedules** in Threat Hunting. Select the finding categories for local notices, then choose **Manage Windows schedules**. Create a schedule from a complete live case with Windows sign-in. The encrypted scheduled copy keeps its own indicators and decisions. Recreate the schedule to apply later edits.

Successful updates compare findings against the previous snapshot. Expected and previously seen findings in that comparison are excluded. A failed update preserves the previous snapshot and pauses the schedule. Notices appear inside the app when it is next active. Review **Investigations → Open latest** for details. No external notification service is required.

## 9. Local threat intelligence

A dated feed can use these CSV columns. Only the indicator is required.

```csv
Indicator,Source,Date,Assessment
portal.example.test,Training feed,2026-06-18,suspicious
portal.example.test,Approved services,2026-06-18,benign
```

Use a UTC date in YYYY-MM-DD format and an assessment of `malicious`, `suspicious`, `benign` or `unknown`. The app retains differing source entries, flags conflicting benign and adverse assessments and labels feeds older than 30 days. Repeated imports of the same normalized entry, source, date and assessment are deduplicated. No indicator is sent to an online reputation provider.

## 10. Expert KQL

Open a Microsoft Graph case. **Expert KQL** uses the [read-only Microsoft Graph hunting endpoint](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0) with the case's approved targets and the connected account. Select up to seven days inside the case, in UTC. Pick one collected table and enter a query such as

```kusto
DeviceProcessEvents
| summarize count() by FileName
| order by count_ desc
```

The editor supports simple field comparisons with literal values, projection, count summaries, sorting and take. It excludes additional tables, unrelated operations and multiple statements. **Review query** shows the exact target and time filters. Only **Run on Microsoft Graph** sends the reviewed query. Check that all entered values are permitted to leave the PC.

The app retains the last successful query, returned schema and up to 100 rows, subject to a 2 MiB result limit. A 101st row triggers a visible limit warning. A service-reported partial response, missing schema, denial or cancellation leaves the previous result in place. Expert output is kept separate from the original evidence, coverage counts and recovery. Save the encrypted case to retain it.

## Verification status

These ten capabilities are implemented in 0.7.0. Local checks use synthetic records and simulated service responses. [Authorized tenant validation](VALIDATION.md) covers live sign-in, permissions, actual retention, service responses, recovery and Windows deployment. The public executable is unsigned.
