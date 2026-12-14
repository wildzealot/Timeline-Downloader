[Timeline Downloader](../README.md) / Build plan

# Threat hunting build plan

Coverage comes first. A hunt that relies on missing network events must explain the gap before an analyst interprets an empty result. The ten upgrades below are planned work. Preview 3 focuses on collecting, recovering and inspecting the underlying data.

## First verify collection recovery

- [x] Retry the exact Graph hunting request after a rate limit. Display the retry time, support cancellation and preserve verified intervals.
- [x] Distinguish skipped windows, failed queries, empty results and category filters. Recalculate categories when reopening cases.
- [x] Exercise a process-only case with a simulated interruption, recover missing tables and retain the original analyst note without collecting verified processes again.
- [ ] [Verify recovery in an authorized live case](VALIDATION.md#verify-incomplete-collection-recovery). Record the before and after totals, unresolved intervals and source comparison. Keep customer records out of public issues.

## Next build

These four tasks can run against local cases. They require no new Microsoft permissions for existing evidence.

### 1. Guided hunting playbooks

- [ ] Add a **Threat Hunting** workspace with a small library of read-only investigations. Start with process ancestry, scheduled task changes, sign-in activity and network activity associated with a selected process.
- [ ] Show the required sources, available time ranges, missing fields and affected devices before running. Link each result to the original timeline record.
- [ ] Test the same playbook with complete data, a filter hiding records, and a missing table. Only the first two can support a complete assessment.

### 2. Bulk indicator matching

- [ ] Accept a pasted list or a local CSV of IP addresses, hostnames, URLs and file hashes. Normalize and validate each entry, retain its source and explain rejected values.
- [ ] Match typed fields across the whole case, including records outside the visible page. Separate a file hash from the digest of the evidence record itself.
- [ ] Verify exact matches and near misses, duplicate indicators, absent fields and reloaded cases. Export matched records with indicator, device, account and time.

### 3. Automated suspicious behavior detection

- [ ] Run versioned, explainable rules after import, collection and recovery. Start with combinations of recorded activities, including new scheduled tasks and changes in process ancestry.
- [ ] Show the supporting event IDs, conditions and any missing evidence. Let analysts dismiss expected activity and review why a rule matched.
- [ ] Test known benign and suspicious synthetic cases. Reprocessing a case should preserve analyst decisions and avoid duplicate findings.

### 4. Risk-based prioritization

- [ ] Group related findings and sort them using visible factors such as Defender severity, indicator reliability and corroborating evidence. Show confidence separately.
- [ ] Include a reason for the priority, source coverage and the next suggested check. Keep analyst dispositions in the encrypted case.
- [ ] Verify stable ordering and make sure missing data cannot produce a clean verdict.

## Then add context and automation

| Order | Upgrade | First deliverable and acceptance check |
| --- | --- | --- |
| 5 | MITRE ATT&CK mapping | The app already displays techniques supplied with alerts. Add reviewed technique IDs to local rules using a versioned [ATT&CK dataset](https://attack.mitre.org/resources/attack-data-and-tools/). Show whether Microsoft or a local rule supplied each mapping. |
| 6 | Automated attack chain reconstruction | Link events by supported process, device, account and alert identifiers. Keep time-only associations visually distinct. Test reused process IDs, missing parents, unrelated concurrent activity and incomplete intervals. |
| 7 | Statistical anomaly detection | Compare rates and first-seen activity against a relevant device or account history. Require comparable coverage and enough observations. Show the baseline or explain why one is unavailable. |
| 8 | Scheduled hunting with notifications | Reuse encrypted Windows schedules to run selected hunts after successful updates. Notify locally about new findings and incomplete runs. Test repeated updates, sign-in expiration and duplicate suppression. External delivery requires approved integration settings. |
| 9 | Threat intelligence enrichment | Start with local, dated indicator feeds. Show provenance, freshness and conflicting assessments. Online providers are optional and require explicit configuration and an explanation of what leaves the device. |
| 10 | Custom KQL editor | Add a separate expert view for authorized, read-only [Graph hunting queries](https://learn.microsoft.com/en-us/graph/api/security-security-runhuntingquery?view=graph-rest-1.0). Preview the query, time range and scope. Preserve the query and returned schema separately from normal collection coverage. Test denied tables, partial results, cancellation and rate limits. |

## Definition of done for every hunt

An analyst can reproduce a finding from the saved case, inspect the underlying events and distinguish direct evidence from inference. Every result states the scope, relevant gaps and rule version. An unavailable source must never be presented as evidence of no activity.
