import { AccessHelp, guideFor, issueSummary, WorkAccess } from './access'
import { fromCoverage, HistoryByTable } from './history'
import { CompareCoverage } from './comparison'
import { categoryPending, countIssue, graphThrottled, onlyCategory, scopeAdvice } from './coverage'
import notices from './notices.txt?raw'
import { version } from '../package.json'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { AlertCircle, ArrowRight, Check, ChevronDown, Download, LoaderCircle, X } from 'lucide-react'
import {
  api,
  type Book,
  categories,
  eventsLabel,
  inputDate,
  localISO,
  num,
  range,
  type Filter,
  type Progress,
  type Report,
  type Alert,
} from './api'

export function Modal({
  title,
  close,
  children,
  problem,
}: {
  title: string
  close?: () => void
  children: ReactNode
  problem: string
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const node = ref.current!
    node.showModal()
    return () => node.close()
  }, [])
  useEffect(() => {
    if (problem) ref.current?.querySelector('[role="alert"]')?.scrollIntoView({ block: 'nearest' })
  }, [problem])
  return (
    <dialog
      ref={ref}
      aria-labelledby="modalTitle"
      onCancel={(e) => {
        e.preventDefault()
        close?.()
      }}
    >
      <div className="line">
        <h2 id="modalTitle">{title}</h2>
        {close && (
          <button className="icon" aria-label="Close dialog" onClick={close}>
            <X />
          </button>
        )}
      </div>
      {problem && guideFor(problem) && <AccessHelp issues={[problem]} />}
      {children}
      {problem && !guideFor(problem) && (
        <p className="problem" role="alert">
          <AlertCircle />
          {problem}
        </p>
      )}
    </dialog>
  )
}

export function FilterForm({ filter, apply }: { filter: Filter; apply: (arg: Partial<Filter>) => void }) {
  const [noted, setNoted] = useState(filter.Noted)
  const [unique, setUnique] = useState(filter.Unique)
  const [kind, setKind] = useState(filter.Kind)
  const [device, setDevice] = useState(filter.Device)
  const [account, setAccount] = useState(filter.Account)
  const [from, setFrom] = useState(filter.From ? new Date(filter.From).toISOString().slice(0, -1) : '')
  const [to, setTo] = useState(filter.To ? new Date(filter.To).toISOString().slice(0, -1) : '')
  const a = inputDate(from),
    b = inputDate(to)
  const invalid = !!a && !!b && a >= b
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        if (!invalid)
          apply({
            Noted: noted,
            Unique: unique,
            Kind: kind,
            Device: device.trim(),
            Account: account.trim(),
            From: a,
            To: b,
          })
      }}
    >
      <label>
        Activity category
        <select value={kind} onChange={(e) => setKind(e.target.value)}>
          <option value="">All categories</option>
          {categories.map((k) => (
            <option key={k}>{k}</option>
          ))}
        </select>
      </label>
      <div className="pair">
        <label>
          Device contains
          <input value={device} onChange={(e) => setDevice(e.target.value)} />
        </label>
        <label>
          Account contains
          <input value={account} onChange={(e) => setAccount(e.target.value)} />
        </label>
      </div>
      <div className="pair">
        <label>
          From (UTC)
          <input
            type="datetime-local"
            min="1970-01-01T00:00"
            max="2199-12-31T23:59"
            step="any"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
        </label>
        <label>
          Until (UTC, exclusive)
          <input
            type="datetime-local"
            min={a ? localISO(a) : '1970-01-01T00:00'}
            max="2199-12-31T23:59"
            step="any"
            value={to}
            onChange={(e) => setTo(e.target.value)}
          />
        </label>
      </div>
      <label className="check">
        <input type="checkbox" checked={noted} onChange={(e) => setNoted(e.target.checked)} />
        Only events with notes
      </label>
      <label className="check">
        <input type="checkbox" checked={unique} onChange={(e) => setUnique(e.target.checked)} />
        Hide exact duplicates
      </label>
      {invalid && <p className="problem">The end must be later than the start.</p>}
      <footer>
        <button
          type="button"
          onClick={() =>
            apply({ ID: 0, Noted: false, Unique: false, Device: '', Account: '', Kind: '', From: 0, To: 0 })
          }
        >
          Clear filters
        </button>
        <button className="primary" disabled={invalid}>
          Apply filters
          <ArrowRight />
        </button>
      </footer>
    </form>
  )
}

export function Coverage({
  report: r,
  status,
  showCategory,
  prepare,
  retry,
  investigate,
  details,
  book,
  alerts,
  save,
  connected,
  compare,
}: {
  report: Report
  status?: ReactNode
  showCategory: (kind: string) => void
  prepare: () => void
  retry: () => void
  investigate: () => void
  details: boolean
  book: Book
  alerts: Alert[]
  save: () => void
  connected: boolean
  compare: () => void
}) {
  const only = onlyCategory(r)
  const throttled = graphThrottled(r)
  const recoverable = book.CanResume && (r.Paused || r.Issues > 0 || countIssue(r))
  const reconnect = connected && (book.LiveIssue || (book.Details && !details))
  return (
    <>
      <h3>
        {eventsLabel(r.Rows)} · {r.Mode}
      </h3>
      <p>{range(r.Start, r.End)}</p>
      {r.Scope && <p>{r.Scope}</p>}
      {status}
      <CompareCoverage report={r} book={book} connected={connected} run={compare} />
      <section aria-label="Events by category">
        <h3>Events by category</h3>
        <p>Entire timeline, including undated events. Select a count to view it with filters cleared.</p>
        <div className="category-summary">
          {(['', ...categories] as const).map((k) => (
            <button key={k} data-kind={k} onClick={() => showCategory(k)}>
              <span>
                {k && <i />}
                {k || 'All'}
              </span>
              <b>{k && categoryPending(r, k) ? 'Pending' : num(k ? (r.CategoryCounts?.[k] ?? 0) : r.Rows)}</b>
            </button>
          ))}
        </div>
        {throttled && !r.RecoveryID && (
          <p className="notice" role="status">
            <b>Microsoft Graph limited the collection.</b> {only && 'Only ' + only + ' events were saved. '}
            Failed and unqueried intervals have unknown counts. Retry gaps keeps the verified records and
            waits automatically if Graph limits requests again.
          </p>
        )}
        {only && !throttled && !r.RecoveryID && (
          <p className="notice">
            <b>Only {only} events were found.</b> {scopeAdvice(r)}
          </p>
        )}
        {recoverable && !r.RecoveryID && (
          <div className="coverage-retry">
            {reconnect ? (
              <button onClick={investigate}>
                Review case connection <ArrowRight />
              </button>
            ) : (
              <button className="primary" onClick={retry}>
                {!connected ? 'Connect and retry gaps' : r.Paused ? 'Resume collection' : 'Retry gaps'}
                <ArrowRight />
              </button>
            )}
            <p>
              Use the original work account. The app rechecks counts and retries missing intervals.{' '}
              {r.Sources.some((s) => s.Provider && s.Provider !== 'Graph hunting') &&
                'Workspace queries may incur charges.'}
            </p>
          </div>
        )}
        {r.Mode === 'Imported files' && (
          <>
            <p>
              Imported files appear below by filename. A zero means the import has no events in that category.
            </p>
            {categories.some((k) => !r.CategoryCounts?.[k]) && (
              <>
                <button onClick={prepare}>
                  Prepare full device collection <ArrowRight />
                </button>
                <p>
                  Review the imported devices and dates before checking Defender. Save your work first.
                  Collection opens a new timeline and leaves the original files unchanged.
                </p>
              </>
            )}
          </>
        )}
      </section>
      {r.Paused && !r.RecoveryID && (
        <p className="notice">Paused · Some intervals are still pending. Resume in Investigations.</p>
      )}
      <AccessHelp
        issues={[...r.Sources.map((s) => s.Issue), ...alerts.map((a) => a.Issue), ...(r.Warnings || [])]}
      />
      {r.Warnings?.map((w) => (
        <p key={w}>{issueSummary(w)}</p>
      ))}
      {r.Duplicates > 0 && <p>{num(r.Duplicates)} exact repeats preserved. Hide them under Filters.</p>}
      <p className={r.Skipped || r.Undated || r.Issues ? 'notice' : ''}>
        {num(r.Skipped)} skipped · {num(r.Undated)} undated · {num(r.Issues)}{' '}
        {r.Mode === 'Microsoft Graph'
          ? r.Issues === 1
            ? 'interval'
            : 'intervals'
          : r.Issues === 1
            ? 'source'
            : 'sources'}{' '}
        incomplete
      </p>
      {!!r.Unmatched?.length && (
        <p className="notice">
          <b>
            {r.Issues || r.Paused || countIssue(r)
              ? 'Targets without verified matches yet'
              : 'No matching records'}
          </b>
          <br />
          {r.Unmatched.join(', ')}
          <br />
          {r.Issues || r.Paused || countIssue(r)
            ? 'Finish checking incomplete intervals before ruling out activity.'
            : 'Check spelling, date range and access for these targets.'}
        </p>
      )}
      <HistoryByTable checks={fromCoverage(r)} end={r.End} />
      <h3>{r.Mode === 'Imported files' ? 'Imported files' : 'Sources'}</h3>
      <div className="sources">
        {r.Sources.map((s, i) => (
          <div key={i}>
            <div className="line">
              <b>{s.Name}</b>
              <span>{s.Issue && s.Provider ? 'Count unknown' : eventsLabel(s.Rows)}</span>
            </div>
            {s.Provider && (
              <small>
                {s.Provider}
                {s.Supplement && ' · Added during the final check'}
              </small>
            )}
            {s.SHA256 && <small>SHA-256 · {s.SHA256}</small>}
            {s.First && (
              <small>
                Observed {s.First} – {s.Last}
              </small>
            )}
            {s.From && (
              <small>
                {s.From} – {s.To}
              </small>
            )}
            {!!(s.Skipped || s.Undated) && (
              <small>
                {s.Skipped} skipped · {s.Undated} undated
              </small>
            )}
            {s.Issue && <small className="bad">{issueSummary(s.Issue)}</small>}
          </div>
        ))}
      </div>
      <p>
        {r.Mode === 'Microsoft Graph'
          ? 'Successful windows match their source count. Zero events may reflect retention or visibility limits. This does not establish full portal coverage.'
          : r.Mode === 'Sample data'
            ? 'These synthetic records are for exploring the app. They never mix with imported or live records.'
            : 'Overlapping exports may contain duplicates. All readable records are preserved. Dates without an offset are treated as UTC. The chart excludes undated rows.'}
      </p>
      <footer>
        <button className="primary" onClick={save}>
          <Download />
          Save coverage report
        </button>
      </footer>
    </>
  )
}

export function ExportForm({
  count,
  report,
  save,
}: {
  count: number
  report: Report
  save: (format: string, all: boolean) => void
}) {
  const [format, setFormat] = useState('jsonl.gz')
  const [all, setAll] = useState(count === 0)
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        save(format, all)
      }}
    >
      <label>
        Include
        <select value={all ? 'all' : 'view'} onChange={(e) => setAll(e.target.value === 'all')}>
          <option disabled={!count} value="view">
            All filtered events ({num(count)})
          </option>
          <option value="all">Entire timeline ({num(report.Rows)})</option>
        </select>
      </label>
      {!all && count < report.Rows && (
        <p className="notice" role="status">
          The current filters exclude {eventsLabel(report.Rows - count)}. Choose <b>Entire timeline</b> above
          to include all categories and dates.
        </p>
      )}
      <label>
        File format
        <select value={format} onChange={(e) => setFormat(e.target.value)}>
          <option value="jsonl.gz">Compressed JSON Lines (.jsonl.gz)</option>
          <option value="jsonl">JSON Lines (.jsonl)</option>
          <option value="csv">Spreadsheet summary (.csv)</option>
        </select>
      </label>
      <p>
        {format === 'csv'
          ? 'CSV contains the visible summary fields, source and bookmark status. Some text is shortened for display. Use JSON Lines for the full records.'
          : 'Includes all original event fields. Bookmark states and coverage are separate from the raw data.'}
      </p>
      <p className="notice">
        {report.Mode === 'Sample data'
          ? 'This export contains synthetic sample data.'
          : 'Event files may contain sensitive information. Choose a protected location.'}
      </p>
      <footer>
        <button className="primary" disabled={!report.Rows}>
          <Download />
          Choose where to save
        </button>
      </footer>
    </form>
  )
}

export function Busy({ progress: p, collection }: { progress: Progress | null; collection: boolean }) {
  const [stopping, setStopping] = useState(false)
  const [elapsed, setElapsed] = useState(0)
  useEffect(() => {
    const start = Date.now()
    const tick = window.setInterval(() => setElapsed(Math.floor((Date.now() - start) / 1000)), 1000)
    return () => window.clearInterval(tick)
  }, [])
  return (
    <div className="busy" role="status">
      <p>
        <LoaderCircle className="spin" />{' '}
        {stopping ? 'Canceling…' : p?.Name || 'Waiting for the desktop app…'}
      </p>
      {p && (
        <>
          {p.Total ? <progress max={p.Total} value={p.Done} /> : <progress />}
          <p>
            {p.Total > 0 && (
              <>
                {num(p.Done)} of {num(p.Total)} processed ·{' '}
              </>
            )}
            {eventsLabel(p.Rows)}
          </p>
        </>
      )}
      {collection && (
        <small aria-live="off">
          {Math.floor(elapsed / 60)}m {elapsed % 60}s elapsed · Large intervals split into smaller requests.
          Verified intervals are saved automatically.
        </small>
      )}
      <footer>
        <button
          disabled={stopping}
          onClick={() => {
            setStopping(true)
            void api.Cancel()
          }}
        >
          {collection ? 'Pause collection' : 'Cancel'}
        </button>
      </footer>
    </div>
  )
}

export function Help({
  sample,
  connected,
  disconnect,
}: {
  sample: () => void
  connected: string
  disconnect: () => void
}) {
  return (
    <>
      <h3>Collect or open a timeline</h3>
      <p>
        Use <b>New collection</b> for Microsoft Graph or <b>Import files</b> to open one or more Defender CSV,
        TSV, JSONL or NDJSON files, including gzip archives. Import related files together to investigate them
        in one view.
      </p>
      <WorkAccess />
      <details>
        <summary>
          <ChevronDown />
          How do I retain more history?
        </summary>
        <p>
          Use an existing Sentinel workspace for previously retained records. For future history, your
          administrator can configure longer Sentinel retention or Defender event streaming. These options can
          incur Azure charges and do not recover expired data.
        </p>
        <p>
          For a local archive, open a live snapshot under Investigations and use Collect new activity before
          your existing retention expires. Windows sign-in also supports optional daily schedules in
          Investigations. They update a separate encrypted copy while you remain signed in to Windows.
        </p>
      </details>
      <details open>
        <summary>
          <ChevronDown />
          Explore events
        </summary>
        <p>
          Select a chart bar to zoom or a category to filter. Press Ctrl+F to search the raw record. Select
          the page number to jump to another page. Select a row and use ↑ or ↓ to move between events. Use
          bookmarks to build a shortlist, then select the bookmark beside Filters to see it.
        </p>
      </details>
      <details>
        <summary>
          <ChevronDown />
          Save and protect your work
        </summary>
        <p>
          Live collections create encrypted local snapshots. Use Save case to keep notes, bookmarks, searches
          and assessments. Reopen on this PC with the same Windows account. Reports and data exports are
          unencrypted. Save them only in a protected location.
        </p>
      </details>
      <details>
        <summary>
          <ChevronDown />
          About Timeline Downloader
        </summary>
        <p>
          Windows {version}. Based on Timeline Downloader by Matthieu Gras, MIT license. This independent
          application is not affiliated with Microsoft.
        </p>
        <details>
          <summary>
            <ChevronDown />
            Software licenses
          </summary>
          <pre className="notices">{notices}</pre>
        </details>
      </details>
      {connected && (
        <div className="hint">
          <Check /> {connected}{' '}
          <button className="link" onClick={disconnect}>
            Disconnect
          </button>
        </div>
      )}
      <footer>
        <button onClick={sample}>Open sample data</button>
      </footer>
    </>
  )
}
