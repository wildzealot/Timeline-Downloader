import notices from './notices.txt?raw'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { AlertCircle, ArrowRight, Check, ChevronDown, Download, LoaderCircle, X } from 'lucide-react'
import {
  api,
  categories,
  eventsLabel,
  inputDate,
  localISO,
  num,
  range,
  type Filter,
  type Progress,
  type Report,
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
      {children}
      {problem && (
        <p className="problem" role="alert">
          <AlertCircle />
          {problem}
        </p>
      )}
    </dialog>
  )
}

export function FilterForm({ filter, apply }: { filter: Filter; apply: (arg: Partial<Filter>) => void }) {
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
        if (!invalid) apply({ Kind: kind, Device: device.trim(), Account: account.trim(), From: a, To: b })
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
      {invalid && <p className="problem">The end must be later than the start.</p>}
      <footer>
        <button type="button" onClick={() => apply({ Device: '', Account: '', Kind: '', From: 0, To: 0 })}>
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

export function Coverage({ report: r, save }: { report: Report; save: () => void }) {
  return (
    <>
      <h3>
        {eventsLabel(r.Rows)} · {r.Mode}
      </h3>
      <p>{range(r.Start, r.End)}</p>
      {r.Scope && <p>{r.Scope}</p>}
      <p className={r.Skipped || r.Undated || r.Issues ? 'notice' : ''}>
        {num(r.Skipped)} skipped · {num(r.Undated)} undated · {num(r.Issues)}{' '}
        {r.Issues === 1 ? 'source' : 'sources'} incomplete
      </p>
      {!!r.Unmatched?.length && (
        <p className="notice">
          <b>No matching records</b>
          <br />
          {r.Unmatched.join(', ')}
          <br />
          Check spelling, date range and access for these targets.
        </p>
      )}
      <div className="sources">
        {r.Sources.map((s, i) => (
          <div key={i}>
            <div className="line">
              <b>{s.Name}</b>
              <span>{eventsLabel(s.Rows)}</span>
            </div>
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
            {s.Issue && <small className="bad">{s.Issue}</small>}
          </div>
        ))}
      </div>
      <p>
        {r.Mode === 'Microsoft Graph'
          ? 'Successful windows match their Graph count. Zero events may reflect retention or visibility limits. This does not establish full portal coverage.'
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

export function Busy({ progress: p }: { progress: Progress | null }) {
  const [stopping, setStopping] = useState(false)
  return (
    <div className="busy" role="status">
      <p>
        <LoaderCircle className="spin" />{' '}
        {stopping ? 'Canceling…' : p?.Name || 'Waiting for the desktop app…'}
      </p>
      {p && (
        <>
          <progress max={p.Total} value={p.Done} />
          <p>
            {num(p.Done)} of {num(p.Total)} processed · {eventsLabel(p.Rows)}
          </p>
        </>
      )}
      <footer>
        <button
          disabled={stopping}
          onClick={() => {
            setStopping(true)
            void api.Cancel()
          }}
        >
          Cancel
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
          Events are indexed in temporary local storage. Replacing the timeline or closing the app clears the
          working copy. Save JSONL for original fields, CSV for a summary with bookmarks, and the coverage
          report for any gaps.
        </p>
      </details>
      <details>
        <summary>
          <ChevronDown />
          About Timeline Downloader
        </summary>
        <p>
          Windows preview 0.1.0. Based on Timeline Downloader by Matthieu Gras, MIT license. This independent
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
