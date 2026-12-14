import { type Book, type Report, num, utc } from './api'
import { AccessHelp, CaseConnection, issueSummary } from './access'
import { ListChecks, ChevronDown } from 'lucide-react'

type Check = NonNullable<Report['Comparison']>

function CheckDetails({
  check,
  followUp = false,
  attached,
}: {
  check: Check
  followUp?: boolean
  attached: boolean
}) {
  const days = check.Intervals || []
  const exceptions = days.filter((v) => v.Issue || v.Saved !== v.Service)
  const groups = new Map<string, typeof days>()
  for (const d of days) {
    const key = d.Table + ' · ' + d.Provider
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push(d)
  }
  const paused = check.State === 'Recovering' && !attached
  return (
    <div className="check-result">
      <h3>
        {followUp
          ? 'Later read-only comparison'
          : check.Automatic
            ? 'Collection completeness'
            : 'Daily count comparison'}
      </h3>
      <div
        className={
          'check-status' + (paused || exceptions.length || check.State !== 'Complete' ? ' pending' : '')
        }
        role="status"
      >
        <strong>
          {paused
            ? 'Verification pending'
            : check.State || (exceptions.length ? 'Review differences' : 'Counts matched')}
        </strong>
        {!!check.Passes && <span>Final check pass {num(check.Passes)}</span>}
        {!!check.Recovered && (
          <span>
            {num(check.Recovered)} {check.Recovered === 1 ? 'record' : 'records'} added
          </span>
        )}
      </div>
      {check.From && check.To && (
        <small>
          {utc(check.From)} – {utc(check.To)} UTC
        </small>
      )}
      {paused ? (
        <p>Open Investigations to resume this snapshot or follow the queued collection.</p>
      ) : (
        check.Reason && <p>{check.Reason}</p>
      )}
      {check.Checked && <small>Last checked {utc(check.Checked).slice(0, 19)} UTC</small>}
      {days.length > 0 && (
        <>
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
                {exceptions.map((v, i) => (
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
            </details>
          )}
          <details>
            <summary>
              <ChevronDown />
              Counts by table and UTC day
            </summary>
            <div className="sources">
              {Array.from(groups, ([name, rows]) => {
                const saved = rows.reduce((n, d) => n + d.Saved, 0)
                const source = rows.some((d) => d.Issue)
                  ? 'Source total unavailable'
                  : num(rows.reduce((n, d) => n + d.Service, 0)) + ' at source'
                return (
                  <details key={name}>
                    <summary>
                      <ChevronDown />
                      {name}
                    </summary>
                    <small>
                      {num(saved)} saved · {source}
                    </small>
                    {rows.map((d, i) => (
                      <div key={i}>
                        <small>
                          {utc(d.From)} – {utc(d.To)} UTC
                        </small>
                        <small>
                          {num(d.Saved)} saved ·{' '}
                          {d.Issue ? issueSummary(d.Issue) : num(d.Service) + ' at source'}
                          {!!d.Recovered && ' · ' + num(d.Recovered) + ' added'}
                        </small>
                        {d.Checked && <small>Checked {utc(d.Checked).slice(0, 19)} UTC</small>}
                      </div>
                    ))}
                  </details>
                )
              })}
            </div>
          </details>
        </>
      )}
    </div>
  )
}

function GraphHistory({ report }: { report: Report }) {
  const history = report.GraphRecovery || []
  if (!history.length) return null
  const pending = history.filter((w) => w.State !== 'Verified')
  const verified = history.filter((w) => w.State === 'Verified')
  return (
    <details className="graph-history" open={pending.length > 0}>
      <summary>
        <ChevronDown />
        Graph recovery · {num(verified.length)} of {num(history.length)}{' '}
        {history.length === 1 ? 'range' : 'ranges'} verified
      </summary>
      <p>
        Rate limits delayed these requests. A deferred range waited for another request. Retries count later
        passes that reached this range.
      </p>
      <div className="sources">
        {[...pending, ...verified].map((w, i) => (
          <div key={i}>
            <strong>
              {w.Table} · {w.Phase} · {w.State}
            </strong>
            <small>
              {utc(w.From)} – {utc(w.To)} UTC
            </small>
            <small>
              {num(w.Limited)} {w.Limited === 1 ? 'rate limit' : 'rate limits'} · {num(w.Deferred)}{' '}
              {w.Deferred === 1 ? 'deferral' : 'deferrals'} · {num(w.Retries)}{' '}
              {w.Retries === 1 ? 'retry' : 'retries'} · {num(w.Saved)} saved
            </small>
            {w.State === 'Waiting' && w.RetryAfter && (
              <small>Next eligible time · {utc(w.RetryAfter)} UTC</small>
            )}
          </div>
        ))}
      </div>
    </details>
  )
}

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
  if (report.Mode !== 'Microsoft Graph') return null
  return (
    <section className="compare-case">
      {check ? <CheckDetails check={check} attached={!!report.RecoveryID} /> : <h3>Compare daily counts</h3>}
      {!!report.CollectionPasses && <p>Collection passes · {num(report.CollectionPasses)}</p>}
      <GraphHistory report={report} />
      {report.Recheck && <CheckDetails check={report.Recheck} followUp attached={false} />}
      {!!check?.Checked && (
        <p>
          Each count covers one table, source and UTC day or partial day. Equal counts cannot confirm
          identical events or retention. Save the case to keep this report.
        </p>
      )}
      {report.Issues || report.Paused || report.RecoveryID ? (
        <p>
          {report.RecoveryID
            ? 'The app runs the final check automatically. You can investigate saved events now.'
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
