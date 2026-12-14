import { type Book, type Report, num, utc } from './api'
import { AccessHelp, CaseConnection, issueSummary } from './access'
import { ListChecks, ChevronDown } from 'lucide-react'

export function CompareCoverage({
  report,
  book,
  connected,
  run,
}: {
  report: Report
  book: Book
  connected: boolean
  run: () => void
}) {
  const check = report.Comparison
  const exceptions = check?.Intervals.filter((v) => v.Issue || v.Saved !== v.Service) ?? []
  if (report.Mode !== 'Microsoft Graph') return null
  return (
    <section className="compare-case">
      <h3>Compare daily counts</h3>
      {check && (
        <>
          <small>Checked {utc(check.Checked).slice(0, 19)} UTC</small>
          <div className="audit-numbers">
            <span>
              <b>{num(check.Matched)}</b>Matched
            </span>
            <span>
              <b>{num(check.Empty)}</b>Both empty
            </span>
            <span>
              <b className={check.Different ? 'bad' : ''}>{num(check.Different)}</b>Different
            </span>
            <span>
              <b className={check.Unavailable ? 'bad' : ''}>{num(check.Unavailable)}</b>Unavailable
            </span>
          </div>
          <AccessHelp issues={exceptions.map((v) => v.Issue)} />
          {exceptions.length > 0 && (
            <details open>
              <summary>
                <ChevronDown />
                Review differences and unavailable intervals
              </summary>
              <div className="sources">
                {exceptions.slice(0, 100).map((v, i) => (
                  <div key={i}>
                    <strong>
                      {v.Table} · {v.Provider}
                    </strong>
                    <small>
                      {utc(v.From)} – {utc(v.To)} UTC
                    </small>
                    <small>
                      {num(v.Saved)} saved · {v.Issue ? issueSummary(v.Issue) : num(v.Service) + ' at source'}
                    </small>
                  </div>
                ))}
              </div>
              {exceptions.length > 100 && (
                <p>Showing the first 100 exceptions. Save the coverage report for the full list.</p>
              )}
            </details>
          )}
          <p>
            Counts are compared by table and UTC day, including partial days. Equal counts cannot confirm
            identical events. Delayed ingestion, changes in visibility and expired data can explain
            differences. Save the case to keep this check.
          </p>
        </>
      )}
      {report.Issues || report.Paused ? (
        <p>
          {report.RecoveryID
            ? 'Count comparison will be available after all intervals are verified.'
            : 'Resolve gaps in Investigations before comparing counts.'}
        </p>
      ) : !connected || book.LiveIssue ? (
        <CaseConnection book={book} connected={connected} />
      ) : (
        <>
          <p>
            Run new read-only queries against the original sources. Workspace queries may incur charges. Your
            saved events stay unchanged.
          </p>
          <button onClick={run}>
            <ListChecks />
            {check ? 'Compare again' : 'Compare with source'}
          </button>
        </>
      )}
    </section>
  )
}
