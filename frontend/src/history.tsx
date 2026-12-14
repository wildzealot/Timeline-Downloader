import { ChevronDown } from 'lucide-react'
import { num, utc, type Plan, type Report } from './api'
import { issueSummary } from './access'

type Interval = Plan['Checks'][number] & { Supplement?: boolean }
const day = 86400000

export function fromCoverage(report: Report) {
  return report.Sources.filter((s) => s.Provider && s.From && s.To).map((s) => ({ ...s, Table: s.Name }))
}

// Keep counts, empty intervals and failures separate. An event time can bound
// observed history for these targets, never a tenant-wide retention setting.
export function HistoryByTable({
  checks,
  end,
  inspect = false,
}: {
  checks: Interval[]
  end: number
  inspect?: boolean
}) {
  const groups = new Map<string, Interval[]>()
  for (const check of checks) {
    const values = groups.get(check.Table) ?? []
    values.push(check)
    groups.set(check.Table, values)
  }
  if (!groups.size) return null
  return (
    <section className="table-history" aria-label="Observed history by table">
      <h3>Observed history by table</h3>
      <p>
        Age is measured from the end of your range. Empty intervals and failed checks leave retention
        unconfirmed.
      </p>
      <div className="history-columns">
        <span>Activity table</span>
        <span>Oldest match · UTC</span>
        <span>Intervals</span>
      </div>
      {Array.from(groups, ([table, intervals]) => {
        const ok = intervals.filter((v) => !v.Issue)
        const withRows = ok.filter((v) => v.Rows > 0)
        const amended = ok.some((v) => v.Supplement)
        const oldest = withRows.reduce((min, v) => {
          const time = Date.parse(v.First)
          return Number.isFinite(time) && time <= end ? Math.min(min, time) : min
        }, Infinity)
        const days = Math.floor((end - oldest) / day)
        const pending = intervals.filter((v) => v.Issue?.startsWith('Not run')).length
        const failed = intervals.length - ok.length - pending
        const empty = ok.length - withRows.length
        const labels = (
          <>
            <span>
              {table}
              <small>
                {ok.length ? num(withRows.reduce((n, i) => n + i.Rows, 0)) + ' matches' : 'Count unknown'}
              </small>
            </span>
            <span>
              {Number.isFinite(oldest) ? (
                <>
                  {new Date(oldest).toISOString().slice(0, 10)}
                  <small>
                    {days === 0 ? 'Under 1 day' : num(days) + (days === 1 ? ' day' : ' days')} before end
                  </small>
                </>
              ) : withRows.length ? (
                'Time unavailable'
              ) : empty ? (
                'No match'
              ) : (
                'Unavailable'
              )}
            </span>
            <span>
              <b>
                {amended
                  ? ok.filter((v) => !v.Supplement).length + ' checked'
                  : withRows.length + ' with data'}
              </b>
              {amended ? <small>Includes recovered rows</small> : empty > 0 && <small>{empty} empty</small>}
              {failed > 0 && <small className="bad">{failed} failed</small>}
              {pending > 0 && <small className="bad">{pending} not run</small>}
            </span>
          </>
        )
        return inspect ? (
          <details key={table}>
            <summary className="history-columns">
              {labels}
              <ChevronDown />
            </summary>
            {intervals.map((v) => (
              <div className="interval-info" key={v.Provider + v.From}>
                <b>
                  {v.Provider} · {v.Issue ? 'Unavailable' : num(v.Rows) + ' matches'}
                </b>
                <small>
                  {utc(v.From)} – {utc(v.To)} UTC
                </small>
                {v.Issue ? (
                  <small className="bad">{issueSummary(v.Issue)}</small>
                ) : (
                  v.First && (
                    <small>
                      Observed {utc(v.First)} – {utc(v.Last)} UTC
                    </small>
                  )
                )}
              </div>
            ))}
          </details>
        ) : (
          <div className="history-columns" key={table}>
            {labels}
          </div>
        )
      })}
    </section>
  )
}
