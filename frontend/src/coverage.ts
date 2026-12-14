import type { Kind, Plan, Report } from './api'

// A table is a possible source, not a promise that every category has rows.
const sources: Record<Kind, string[]> = {
  Process: ['DeviceProcessEvents'],
  Network: ['DeviceNetworkEvents'],
  File: ['DeviceFileEvents', 'DeviceImageLoadEvents'],
  'Sign-in': ['DeviceLogonEvents', 'IdentityLogonEvents', 'EntraIdSignInEvents'],
  Registry: ['DeviceRegistryEvents'],
  Other: ['DeviceEvents'],
  Alert: ['AlertEvidence'],
}

export function onlyCategory(report: Report) {
  const counts = report.CategoryCounts
  if (!counts || !report.Rows) return
  return (Object.keys(counts) as Kind[]).find((kind) => counts[kind] === report.Rows)
}

export function countIssue(report: Report) {
  return [report.Comparison, report.Recheck].some(
    (c) =>
      !!c &&
      (!!c.Different ||
        !!c.Unavailable ||
        (!!c.State && c.State !== 'Complete') ||
        (!!c.Automatic && !c.Intervals?.length)),
  )
}

function unresolved(report: Report, kind: Kind) {
  return [report.Comparison, report.Recheck].some((c) =>
    c?.Intervals?.some((d) => sources[kind].includes(d.Table) && (d.Issue || d.Saved !== d.Service)),
  )
}

export function matchingSource(plan: Plan) {
  const tables = new Set(plan.Checks.filter((c) => !c.Issue && c.Rows > 0).map((c) => c.Table))
  if (tables.size === 1) return [...tables][0]
}

// Include the whole first and last observed minute, without proposing a
// future end or silently substituting a recent window for an undated file.
export function importedRange(report: Report, now: number) {
  if (!report.End || report.Start >= now || report.End > now) return { from: '', to: '' }
  const end = Math.min(now, Math.ceil(report.End / 60000) * 60000)
  return {
    from: new Date(report.Start).toISOString().slice(0, 16),
    to: new Date(end).toISOString().slice(0, -1),
  }
}

export function scopeAdvice(report: Report) {
  if (report.Mode === 'Imported files') {
    return 'Check whether the original export was filtered. Choose Entire timeline when exporting or import related files together.'
  }
  if (report.Paused || report.Issues || countIssue(report)) {
    return 'Review the incomplete intervals below. Resume the case or retry gaps from Investigations.'
  }
  return 'Review the tables and date range below. A new device collection selects all device tables and alert evidence by default.'
}

// Older snapshots persist human-readable errors. They may contain several
// "Not run" intervals for the same provider after just one failed request.
export function graphThrottled(report: Report) {
  return (
    report.GraphRecovery?.some((w) => w.State === 'Waiting') ||
    report.Sources.some((s) => s.Provider === 'Graph hunting' && /throttl|rate limit|HTTP 429/i.test(s.Issue))
  )
}

export function categoryPending(report: Report, kind: Kind) {
  return (
    !!report.RecoveryID &&
    !report.CategoryCounts?.[kind] &&
    (unresolved(report, kind) ||
      report.Sources.some((s) => sources[kind].includes(s.Name) && !!s.Issue && s.Retryable))
  )
}

export function missingCategory(report: Report, kind: Kind) {
  const names = sources[kind]
  if (unresolved(report, kind))
    return report.RecoveryID
      ? 'The app is retrying the final count check. Open Coverage to follow progress.'
      : 'Final counts are unresolved for this category. Check the affected tables and dates in Coverage.'
  if (report.Mode === 'Defender stream')
    return 'Check which tables your organization streams and which files have reached the selected folder.'
  if (report.RecoveryID && report.Sources.some((s) => names.includes(s.Name) && s.Issue)) {
    return 'Some intervals are pending. The timeline updates after each recovery pass. See the recovery queue for details.'
  }
  if (report.Mode === 'Imported files') {
    const issue = report.Skipped || report.Issues ? ' Check skipped rows and excluded files in Coverage.' : ''
    return (
      'Check the original export or import related files together. A common source is ' +
      names[0] +
      '.' +
      issue
    )
  }
  const intervals = report.Sources.filter((s) => names.includes(s.Name))
  if (intervals.some((s) => s.Issue) && graphThrottled(report)) {
    return 'Collection was interrupted by a Microsoft Graph rate limit. Open Coverage to retry missing intervals.'
  }
  if (intervals.some((s) => s.Issue)) {
    return 'Some source checks failed. Review Coverage and retry gaps in Investigations when access is available.'
  }
  if (report.Paused)
    return 'Collection is paused. Resume it from Investigations to check the remaining intervals.'
  if (!intervals.length) {
    return kind === 'Alert'
      ? 'No AlertEvidence source is listed. Select Include alert evidence in a new collection.'
      : 'No ' + names[0] + ' source is listed. Check the targets and activity tables in a new collection.'
  }
  if (intervals.every((s) => !s.Rows)) {
    return 'The related tables returned no rows. Check the targets, date range and available history in Coverage.'
  }
  return 'The related sources have records in other categories. Review the source counts in Coverage.'
}
