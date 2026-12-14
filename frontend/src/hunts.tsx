import { useEffect, useRef, useState } from 'react'
import {
  CaseSensitive,
  ChevronLeft,
  ChevronRight,
  Clock3,
  FileSearch,
  GitBranch,
  Layers3,
  ListFilter,
  Network,
  Search,
  SquareTerminal,
} from 'lucide-react'
import { api, displayTime, num, utc, type Report } from './api'
import './hunts.css'

export type HuntQuery = { Tab: string; Search: string; State: string; Page: number; Anchor: number }
type EventRow = {
  ID: number
  Time: string
  Device: string
  Account: string
  Activity: string
  Detail: string
  Source: string
  Parent: number
  Relation: string
  Indicator: string
  Field: string
}
type Book = {
  Key: string
  Name: string
  Source: string
  Needs: string
  First: string
  Last: string
  Example: string
  Count: number
  Missing: number
  Devices: number
  Linked: number
  Coverage: string
}
type Finding = {
  Key: string
  Rule: string
  Family: string
  Title: string
  Context: string
  Reason: string
  Check: string
  Mapping: string
  Priority: string
  State: string
  Confidence: string
  Score: number
  Count: number
  Factors: string[]
  Evidence: number[]
}
type Indicator = {
  Original: string
  Kind: string
  Value: string
  Source: string
  Date: string
  Assessment: string
  Conflict: boolean
  Line: number
}
export type ExpertRun = {
  Query: string
  Input: string
  From: number
  To: number
  Completed: string
  Schema: { Name: string; Type: string }[]
  Rows: string[]
  Limited: boolean
}
export type FeedResult = {
  Added: number
  Duplicates: number
  Rejected: number
  Problems: string[]
  Canceled: boolean
}
export type HuntPage = {
  Findings: Finding[]
  Rows: EventRow[]
  Feed: Indicator[]
  Scope: string
  Baseline: string
  Books: Book[]
  Count: number
  Active: number
  Expected: number
  Matches: number
  Entries: number
  Conflicts: number
  Selection: string[]
  Anchor: EventRow | null
  Expert: ExpertRun | null
}
type Props = {
  visible: boolean
  jump?: { Tab: string; Anchor: number }
  report: Report
  connected: boolean
  go: (id: number) => void
  fail: (ex: unknown) => void
  edited: () => void
  count: (n: number) => void
  run: <T>(label: string, fn: () => Promise<T>, done: (v: T) => void) => Promise<void>
  exportMatches: () => void
  connect: () => void
  schedules: () => void
  coverage: () => void
}
const initial: HuntQuery = { Tab: 'findings', Page: 0, Search: '', State: 'Active', Anchor: 0 }
const families = ['Behavior', 'Indicators', 'Defender', 'Anomalies']
const defaults = (n: number) => new Date(n).toISOString().slice(0, 16)
const start = (report: Report) =>
  defaults(Math.ceil(Math.max(report.Start, report.End - 86400000) / 60000) * 60000)
const end = (report: Report) => defaults(report.End)

export function useHuntNotices(notify: (s: string) => void) {
  useEffect(() => {
    if (!api?.Schedules) return
    let active = true
    async function poll() {
      if (document.hidden) return
      try {
        const jobs = await api.Schedules()
        if (!active) return
        let added = 0,
          review = 0
        for (const j of jobs) {
          if (j.State === 'Updating') continue
          const key = 'hunt-notice-' + j.ID
          const previous = localStorage.getItem(key)
          const stamp = [j.Last, j.State, j.TotalFindings || 0].join('|')
          if (previous === stamp) continue
          added += Math.max(0, (j.TotalFindings || 0) - Number(previous?.split('|')[2] || 0))
          if (j.State !== 'Scheduled') review++
          localStorage.setItem(key, stamp)
        }
        if (added || review)
          notify(
            [
              added ? num(added) + (added === 1 ? ' new scheduled finding' : ' new scheduled findings') : '',
              review
                ? num(review) + (review === 1 ? ' schedule needs attention' : ' schedules need attention')
                : '',
              'Open Investigations to review',
            ]
              .filter(Boolean)
              .join(' · '),
          )
      } catch {
        /* The schedule panel reports any local storage errors. */
      }
    }
    void poll()
    const timer = setInterval(poll, 60000)
    document.addEventListener('visibilitychange', poll)
    return () => {
      active = false
      clearInterval(timer)
      document.removeEventListener('visibilitychange', poll)
    }
  }, [notify])
}

function Expert({ p, saved, refresh }: { p: Props; saved: ExpertRun | null; refresh: () => void }) {
  const table =
    p.report.Sources.find((s) => s.Name === 'DeviceProcessEvents')?.Name ||
    p.report.Sources.find((s) => s.From && s.To && !s.Issue)?.Name ||
    p.report.Sources[0]?.Name
  const [input, write] = useState(
    saved?.Input ||
      (table === 'DeviceProcessEvents'
        ? 'DeviceProcessEvents\n| summarize count() by FileName\n| order by count_ desc'
        : (table || 'DeviceEvents') + '\n| summarize count()'),
  )
  const [from, setFrom] = useState(saved ? defaults(saved.From) : start(p.report))
  const [to, setTo] = useState(saved ? defaults(saved.To) : end(p.report))
  const [plan, review] = useState<ExpertRun>()
  const a = Date.parse(from + 'Z'),
    b = Date.parse(to + 'Z')
  const current = plan?.Input === input && plan.From === a && plan.To === b ? plan : null
  if (p.report.Mode !== 'Microsoft Graph')
    return (
      <div className="hunt-guide">
        <h2>Expert KQL</h2>
        <p>
          Open or collect a Microsoft Graph case to query its approved devices and accounts. Sample data and
          imported files have no authorized Graph scope.
        </p>
      </div>
    )
  return (
    <div className="hunt-guide">
      <h2>Expert KQL</h2>
      <p>
        Run a read-only Microsoft Graph query against the targets below. The latest successful result stays
        separate from timeline events and coverage. Save the encrypted case to keep it.
      </p>
      <strong>{p.report.Scope}</strong>
      <div className="hunt-tools">
        <label>
          From UTC <input type="datetime-local" value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label>
          Until UTC <input type="datetime-local" value={to} onChange={(e) => setTo(e.target.value)} />
        </label>
        <small>Up to 7 days · End excluded</small>
      </div>
      <textarea
        className="code"
        spellCheck={false}
        aria-label="KQL query"
        value={input}
        rows={5}
        maxLength={8192}
        onChange={(e) => write(e.target.value)}
      />
      <small>
        Start with one selected table. Use simple where comparisons, project, summarize count() by fields,
        order by or take. Use a vertical bar between steps.
      </small>
      <div className="hunt-tools">
        <button
          disabled={!(a < b) || !input.trim()}
          onClick={() => api.PreviewQuery(input, a, b).then(review).catch(p.fail)}
        >
          Review query
        </button>
        {current &&
          (p.connected ? (
            <button
              className="primary"
              onClick={() =>
                p.run(
                  'Running Graph query',
                  () => api.RunQuery(input, a, b, current.Query),
                  () => {
                    p.edited()
                    refresh()
                  },
                )
              }
            >
              Run on Microsoft Graph
            </button>
          ) : (
            <button className="primary" onClick={p.connect}>
              Connect to Microsoft
            </button>
          ))}
      </div>
      {current && (
        <>
          <b>Exact query sent to Graph</b>
          <pre>{current.Query}</pre>
          <small>The extra row checks whether the 100-row display limit was reached.</small>
        </>
      )}
      {saved && (
        <>
          <h3>Last completed result · {utc(saved.Completed)} UTC</h3>
          <pre>{saved.Query}</pre>
          <p>
            {saved.Limited
              ? 'First 100 rows only. Narrow the scope to see remaining rows.'
              : num(saved.Rows?.length || 0) + ' rows returned'}
          </p>
          <small>{saved.Schema.map((c) => c.Name + ' (' + c.Type + ')').join(' · ')}</small>
          {saved.Rows?.map((row, n) => (
            <pre key={n}>{row}</pre>
          ))}
        </>
      )}
    </div>
  )
}

function freshness(day: string) {
  if (!day) return 'Undated'
  const days = Math.floor((Date.now() - Date.parse(day + 'T00:00:00Z')) / 86400000)
  return day + ' · ' + (days > 30 ? 'Older than 30 days' : days === 0 ? 'Today' : days + 'd ago')
}

export function Hunting(p: Props) {
  const { report, jump, fail, count } = p
  const [q, set] = useState(initial)
  const [result, show] = useState<{ q: HuntQuery; page: HuntPage }>()
  const [revision, reload] = useState(0)
  const [selected, pick] = useState('')
  const [list, write] = useState('')
  const [feed, summary] = useState<FeedResult>()
  const [confirm, ask] = useState(false)
  const [record, setRecord] = useState('')
  const scroll = useRef<HTMLDivElement>(null)
  const refresh = () => reload((n) => n + 1)
  const to = (Tab: string, Anchor = 0) => {
    set({ ...initial, Tab, Anchor })
    ask(false)
    pick('')
    if (scroll.current) scroll.current.scrollTop = 0
  }
  useEffect(() => {
    if (jump) {
      to(jump.Tab, jump.Anchor)
      setRecord(String(jump.Anchor))
    }
  }, [jump])
  useEffect(() => {
    if (!api?.Hunts) return
    let active = true
    const timer = setTimeout(
      () =>
        api
          .Hunts(q)
          .then((page) => {
            if (!active) return
            count(page.Active)
            if (!page.Count && q.Page > 0) {
              set({ ...q, Page: q.Page - 1 })
              return
            }
            show({ q, page })
          })
          .catch((ex) => {
            if (active) fail(ex)
          }),
      q.Search ? 160 : 0,
    )
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [report, q, revision, count, fail])
  const d = result?.page
  if (!p.visible) return null
  if (!d) return <section className="hunt panel">Preparing case findings…</section>
  const tab = q.Tab
  const ready = q === result.q
  const book = d.Books.find((b) => b.Key === tab)
  const section = book ? 'guides' : tab === 'feed' ? 'matches' : tab
  const finding = d.Findings?.find((f) => f.Key === selected) ?? d.Findings?.[0]
  const focused = q.Anchor > 0
  const counts = d.Count
  const tabs = [
    ['findings', 'Findings', Layers3, d.Active],
    ['guides', 'Guided hunts', ListFilter],
    ['matches', 'Indicators', CaseSensitive, d.Entries],
    ['chain', 'Activity chain', GitBranch],
    ['schedule', 'Schedules', Clock3],
    ['expert', 'Expert KQL', SquareTerminal],
  ] as const
  function disposition(f: Finding, state: string) {
    api
      .ReviewFinding(f.Key, state)
      .then(() => {
        refresh()
        p.edited()
      })
      .catch(fail)
  }
  function submit(action: string) {
    void p.run(
      'Matching indicators',
      () => api.Indicators(list, action),
      (v) => {
        if (v.Canceled) return
        summary(action === 'clear' ? undefined : v)
        ask(false)
        if (v.Added || action === 'clear') {
          if (action === 'paste' || action === 'clear') write('')
          p.edited()
          to('matches')
        }
        refresh()
      },
    )
  }
  const familiesOn = d.Selection?.length ? d.Selection : families
  const pager = (
    <div className="hunt-tools hunt-filter">
      <label className="hunt-search">
        <Search />
        <input
          type="search"
          placeholder="Filter these results"
          aria-label="Filter these results"
          value={q.Search}
          onChange={(e) => set({ ...q, Search: e.target.value, Page: 0 })}
        />
      </label>
      {tab === 'findings' && (
        <select
          aria-label="Disposition"
          value={q.State}
          onChange={(e) => set({ ...q, State: e.target.value, Page: 0 })}
        >
          <option value="Active">Active ({d.Active})</option>
          <option>Investigating</option>
          <option value="Expected">Expected ({d.Expected})</option>
        </select>
      )}
      <span className="hunt-spacer" />
      <small>
        {!ready
          ? 'Updating…'
          : counts
            ? num(1 + q.Page * 25) + '–' + num(Math.min(counts, (q.Page + 1) * 25)) + ' of ' + num(counts)
            : '0 results'}
      </small>
      <button
        className="icon"
        aria-label="Previous results"
        disabled={!ready || !q.Page}
        onClick={() => set({ ...q, Page: q.Page - 1 })}
      >
        <ChevronLeft />
      </button>
      <button
        className="icon"
        aria-label="Next results"
        disabled={!ready || (q.Page + 1) * 25 >= counts}
        onClick={() => set({ ...q, Page: q.Page + 1 })}
      >
        <ChevronRight />
      </button>
    </div>
  )
  const empty = (
    <p className="hunt-empty">
      {q.Search
        ? 'No results for this filter.'
        : tab === 'chain'
          ? 'Choose a record from the timeline to trace its activity.'
          : tab === 'findings'
            ? 'No findings in this view.'
            : tab === 'network' && focused
              ? 'No connections could be linked to this process by stable ID.'
              : 'No matching evidence in this case.'}{' '}
      Missing sources or fields can hide activity.{' '}
      <button className="link" onClick={p.coverage}>
        Review coverage
      </button>
    </p>
  )
  return (
    <section className="hunt panel" aria-label="Threat Hunting workspace">
      <div className="hunt-tools hunt-tabs">
        {tabs.map(([id, title, Icon, n]) => (
          <button key={id} aria-pressed={section === id} onClick={() => to(id)}>
            <Icon />
            {title}
            {n !== undefined && <b>{num(n)}</b>}
          </button>
        ))}
      </div>
      <div className="hunt-scope">
        <span>
          <b>Whole case</b> · {d.Scope} · Same-category repeats excluded
        </span>
        <button className="link" onClick={p.coverage}>
          Review coverage
        </button>
      </div>
      <div className="hunt-content" ref={scroll}>
        {tab === 'findings' && (
          <>
            <div className="hunt-baseline">{d.Baseline}</div>
            {pager}
            {ready &&
              (finding ? (
                <div className="hunt-columns">
                  <div className="hunt-list">
                    {d.Findings.map((f) => (
                      <button
                        key={f.Key}
                        className="hunt-choice"
                        aria-pressed={finding.Key === f.Key}
                        onClick={() => pick(f.Key)}
                      >
                        <span className={'hunt-rank ' + f.Priority}>{f.Score}</span>
                        <span>
                          <strong>{f.Title}</strong>
                          <small>{f.Context}</small>
                        </span>
                        <span className="hunt-meta">
                          {f.Family}
                          <small>{f.State}</small>
                        </span>
                      </button>
                    ))}
                  </div>
                  <div className="hunt-detail" key={finding.Key}>
                    <div className="hunt-tools">
                      <span className={'hunt-priority ' + finding.Priority}>{finding.Priority} priority</span>
                      <small>{finding.Rule}</small>
                    </div>
                    <h2>{finding.Title}</h2>
                    <strong>{finding.Context}</strong>
                    <p>{finding.Reason}</p>
                    {finding.Mapping && <p className="hunt-mapping">{finding.Mapping}</p>}
                    <h3>
                      Evidence · {num(finding.Count)} {finding.Count > 25 ? '(first 25 shown)' : ''}
                    </h3>
                    <div className="hunt-tools">
                      {finding.Evidence.map((id) => (
                        <button key={id} onClick={() => p.go(id)}>
                          #{id}
                        </button>
                      ))}
                      <button
                        onClick={() => {
                          setRecord(String(finding.Evidence[0]))
                          to('chain', finding.Evidence[0])
                        }}
                      >
                        <GitBranch />
                        Trace activity
                      </button>
                    </div>
                    <h3>Why this priority</h3>
                    <p>
                      {finding.Factors.join(' · ')}
                      <br />
                      Confidence in the match · {finding.Confidence}
                    </p>
                    <h3>Next check</h3>
                    <p>{finding.Check}</p>

                    <div className="hunt-tools">
                      {finding.State === 'Expected' ? (
                        <button onClick={() => disposition(finding, 'Open')}>Restore finding</button>
                      ) : (
                        <>
                          <button
                            className="primary"
                            onClick={() =>
                              disposition(finding, finding.State === 'Open' ? 'Investigating' : 'Open')
                            }
                          >
                            {finding.State === 'Open' ? 'Investigate' : 'Return to open'}
                          </button>
                          <button onClick={() => disposition(finding, 'Expected')}>Mark expected</button>
                        </>
                      )}
                    </div>
                  </div>
                </div>
              ) : (
                empty
              ))}
          </>
        )}
        {tab === 'guides' && (
          <>
            <p className="hunt-intro">
              Choose a hunt to inspect the whole case. Check the recorded dates and missing fields before
              interpreting the results.
            </p>
            <div className="hunt-guides">
              {d.Books.map((b, i) => {
                const Icon = [GitBranch, Clock3, FileSearch, Network][i]
                return (
                  <article key={b.Key}>
                    <div className="hunt-tools">
                      <Icon />
                      <h2>{b.Name}</h2>
                      <span className="hunt-spacer" />
                      <b>{num(b.Count)} events</b>
                    </div>
                    <strong>{b.Source}</strong>
                    <p>{b.Needs}</p>
                    <small>
                      {b.First ? displayTime(b.First) + ' – ' + displayTime(b.Last) : 'No dated records'} ·{' '}
                      {num(b.Devices)} {b.Devices === 1 ? 'device' : 'devices'}
                    </small>
                    {b.Example && (
                      <small>
                        {b.Example}
                        {b.Devices > 3 ? ' and ' + (b.Devices - 3) + ' more' : ''}
                      </small>
                    )}
                    <b>
                      {b.Count
                        ? num(b.Missing) + (b.Missing === 1 ? ' incomplete record' : ' incomplete records')
                        : 'No matching events'}{' '}
                      · {b.Coverage}
                    </b>
                    <div className="hunt-tools">
                      <button aria-label={'Open hunt · ' + b.Name} onClick={() => to(b.Key)}>
                        Open hunt <ChevronRight />
                      </button>
                      {b.Key === 'network' && <small>{num(b.Linked)} verified process links</small>}
                    </div>
                  </article>
                )
              })}
            </div>
          </>
        )}
        {book && (
          <div className="hunt-tools">
            <button onClick={() => to('guides')}>
              <ChevronLeft />
              All hunts
            </button>
            <h3>{book.Name}</h3>
            <small>
              {book.Missing} incomplete · {book.Coverage}
            </small>
            {focused && <button onClick={() => to('network')}>Process #{q.Anchor} ×</button>}
            {tab === 'network' && <button onClick={() => to('process')}>Choose process</button>}
          </div>
        )}
        {tab === 'chain' && (
          <>
            <form
              className="hunt-tools"
              onSubmit={(e) => {
                e.preventDefault()
                to('chain', Number(record))
              }}
            >
              <label>
                Timeline record{' '}
                <input
                  type="number"
                  min={1}
                  max={report.Rows}
                  required
                  value={record}
                  onChange={(e) => setRecord(e.target.value)}
                  placeholder="Event ID"
                />
              </label>
              <button>Trace activity</button>
              {ready && focused && !d.Anchor && <b>Record unavailable or excluded as a repeat.</b>}
            </form>
            <p>
              Solid lines show recorded process or alert IDs. Dashed lines show nearby activity on the same
              device. Timing alone cannot establish causation.
            </p>
          </>
        )}
        {section === 'matches' && (
          <>
            <div className="hunt-input">
              <textarea
                aria-label="Paste indicators"
                rows={3}
                spellCheck={false}
                value={list}
                placeholder={
                  'One IP, hostname, URL or file hash per line' +
                  (report.Mode === 'Sample data' ? '\nTry portal.example.test or 198.51.100.24' : '')
                }
                onChange={(e) => write(e.target.value)}
              />
              <div className="hunt-tools">
                <button className="primary" disabled={!list.trim()} onClick={() => submit('paste')}>
                  Add and match
                </button>
                <button onClick={() => submit('csv')}>Open CSV</button>
              </div>
            </div>
            <small>
              Local matching only. CSV columns can include Indicator, Source, Date (YYYY-MM-DD) and Assessment
              (malicious, suspicious, benign or unknown). Save the case to keep your list.
            </small>
            {feed && (
              <div role="status">
                {feed.Added} added · {feed.Duplicates} {feed.Duplicates === 1 ? 'duplicate' : 'duplicates'} ·{' '}
                {feed.Rejected} rejected{' '}
                {feed.Problems?.map((s) => (
                  <p key={s}>{s}</p>
                ))}
              </div>
            )}
            <div className="hunt-tools">
              <button aria-pressed={tab === 'matches'} onClick={() => to('matches')}>
                Matches · {num(d.Matches)}
              </button>
              <button aria-pressed={tab === 'feed'} onClick={() => to('feed')}>
                Sources · {num(d.Entries)}
              </button>
              {d.Conflicts > 0 && (
                <b>
                  {d.Conflicts} {d.Conflicts === 1 ? 'indicator' : 'indicators'} with conflicting assessments
                </b>
              )}
              <span className="hunt-spacer" />
              <button disabled={!d.Matches} onClick={p.exportMatches}>
                Export all matches
              </button>
              {confirm ? (
                <>
                  <button onClick={() => submit('clear')}>Remove all entries</button>
                  <button onClick={() => ask(false)}>Cancel</button>
                </>
              ) : (
                <button disabled={!d.Entries} onClick={() => ask(true)}>
                  Clear list
                </button>
              )}
            </div>
          </>
        )}
        {(book || tab === 'chain' || section === 'matches') && (
          <>
            {pager}
            {ready &&
              (!counts
                ? empty
                : tab === 'feed'
                  ? d.Feed.map((i, n) => (
                      <div className="hunt-row" key={n}>
                        <span>
                          <b>
                            {i.Kind} · {i.Original}
                          </b>
                          <small>{i.Value}</small>
                        </span>
                        <span>
                          {i.Source} · line {i.Line}
                          <small>{freshness(i.Date)}</small>
                        </span>
                        <b>
                          {i.Assessment}
                          {i.Conflict ? ' · Conflict' : ''}
                        </b>
                      </div>
                    ))
                  : d.Rows.map((r) => (
                      <div
                        className={'hunt-row ' + (r.Relation?.includes('·') ? 'near' : '')}
                        key={r.ID + ':' + r.Indicator}
                      >
                        <span>
                          <button className="link" onClick={() => p.go(r.ID)}>
                            #{r.ID} · {r.Activity}
                          </button>
                          <small>
                            {displayTime(r.Time)} · {r.Source}
                          </small>
                          <small>{[r.Device, r.Account].filter(Boolean).join(' · ')}</small>
                        </span>
                        <span>
                          <b>{r.Relation || r.Indicator}</b>
                          {r.Field && <small>{r.Field}</small>}
                          <span>{r.Detail}</span>
                        </span>
                        <div className="hunt-tools">
                          {r.Parent > 0 && (
                            <button onClick={() => p.go(r.Parent)}>Process #{r.Parent}</button>
                          )}
                          {tab === 'process' && (
                            <button onClick={() => to('network', r.ID)}>Connections</button>
                          )}
                          {tab !== 'chain' && (
                            <button
                              onClick={() => {
                                setRecord(String(r.ID))
                                to('chain', r.ID)
                              }}
                            >
                              Trace
                            </button>
                          )}
                        </div>
                      </div>
                    )))}
          </>
        )}
        {tab === 'schedule' && (
          <div className="hunt-guide">
            <h2>Daily hunting</h2>
            <p>
              After a successful Windows update of this case, the app checks the new evidence and compares
              findings with the previous snapshot. Select the categories to include in local notifications.
              Expected findings are excluded.
            </p>
            {families.map((v) => (
              <label className="hunt-check" key={v}>
                <input
                  type="checkbox"
                  checked={familiesOn.includes(v)}
                  onChange={(e) =>
                    api
                      .SelectHunts(e.target.checked ? [...familiesOn, v] : familiesOn.filter((x) => x !== v))
                      .then(() => {
                        refresh()
                        p.edited()
                      })
                      .catch(fail)
                  }
                />
                {v}
              </label>
            ))}
            <p>
              Choose these settings before creating a schedule. Recreate an existing schedule to apply
              changes. Incomplete updates keep the prior snapshot. Review notices here in the app after
              reopening it.
            </p>
            <div>
              <button onClick={p.schedules}>Manage Windows schedules</button>
            </div>
          </div>
        )}
        {tab === 'expert' && ready && <Expert p={p} saved={d.Expert} refresh={refresh} />}
      </div>
    </section>
  )
}
