import { useEffect, useState } from 'react'
import {
  ShieldAlert,
  FilePenLine,
  ArrowDown,
  ArrowUp,
  Bookmark,
  Boxes,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  File,
  Funnel,
  Grid2x2,
  Search,
  Share2,
  Terminal,
  UserRound,
  X,
} from 'lucide-react'
import {
  api,
  message,
  num,
  displayTime,
  clockISO,
  zone,
  type Entry,
  type Page,
  type Filter,
  type Kind,
} from './api'

function PageJump({ page, go }: { page: Page; go: (index: number) => void }) {
  const [editing, edit] = useState(false)
  if (!editing)
    return (
      <button className="pagenum" title="Jump to page" onClick={() => edit(true)}>
        Page {num(page.Number)} of {num(page.Pages)}
      </button>
    )
  return (
    <form
      className="jump"
      onSubmit={(ev) => {
        ev.preventDefault()
        const n = Number(new FormData(ev.currentTarget).get('index'))
        if (n >= 1 && n <= page.Pages) {
          go(n)
          edit(false)
        }
      }}
    >
      <input
        type="number"
        autoFocus
        aria-label="Page number"
        name="index"
        min={1}
        max={page.Pages}
        required
        defaultValue={page.Number}
        onFocus={(e) => e.target.select()}
        onKeyDown={(e) => {
          if (e.key === 'Escape') edit(false)
        }}
      />
      <button>Go</button>
    </form>
  )
}

const icons = {
  Alert: ShieldAlert,
  Process: Terminal,
  Network: Share2,
  File,
  Registry: Grid2x2,
  'Sign-in': UserRound,
  Other: Boxes,
}
function Badge({ kind }: { kind: Kind }) {
  const Icon = icons[kind]
  return (
    <span className="badge" data-kind={kind}>
      <Icon />
    </span>
  )
}
function Star({ event, toggle }: { event: Entry; toggle: (e: Entry) => void }) {
  const label = event.Bookmarked ? 'Remove bookmark' : 'Bookmark event'
  return (
    <button
      title={label}
      aria-label={label}
      aria-pressed={event.Bookmarked}
      className="icon star"
      onClick={(e) => {
        e.stopPropagation()
        toggle(event)
      }}
    >
      <Bookmark />
    </button>
  )
}

type Props = {
  page: Page
  selected: Entry | undefined
  pick: (e: Entry) => void
  toggle: (e: Entry) => void
  filter: Filter
  update: (patch: Partial<Filter>) => void
  filters: () => void
  reset: () => void
}
export function Events({ page, selected, pick, toggle, filter, update, filters, reset }: Props) {
  const [q, setQ] = useState(filter.Search)
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (
        (e.ctrlKey || e.metaKey) &&
        e.key.toLowerCase() === 'f' &&
        !document.querySelector('dialog[open]')
      ) {
        e.preventDefault()
        document.querySelector<HTMLInputElement>('.search input')?.select()
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  useEffect(() => setQ(filter.Search), [filter.Search])
  useEffect(() => {
    if (q === filter.Search) return
    const timer = setTimeout(() => update({ Search: q }), 200)
    return () => clearTimeout(timer)
  }, [q, filter.Search, update])
  const filtered = !!(
    filter.Kind ||
    filter.Device ||
    filter.Account ||
    filter.From ||
    filter.To ||
    filter.Unique ||
    filter.Noted ||
    filter.ID
  )
  return (
    <section className="panel events">
      <div className="tools line">
        <h2>Events</h2>
        <span className="total" aria-live="polite">
          {num(page.Total)}
        </span>
        <label className="search">
          <Search />
          <input
            aria-label="Search events"
            title="Search all event fields (Ctrl+F)"
            type="search"
            placeholder="Search events"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </label>
        <button onClick={filters} className={filtered ? 'active' : ''}>
          <Funnel />
          Filters
        </button>
        <button
          className={'square star ' + (filter.Marked ? 'active' : '')}
          title="Show only bookmarked events"
          aria-label="Show only bookmarked events"
          aria-pressed={filter.Marked}
          onClick={() => update({ Marked: !filter.Marked })}
        >
          <Bookmark />
        </button>
      </div>
      {(filtered || filter.Marked || filter.Search) && (
        <div className="criteria">
          <span>
            {[
              filter.Kind,
              filter.Noted && 'With notes',
              filter.Unique && 'Unique',
              filter.ID ? 'Record #' + filter.ID : '',
              filter.Device && 'Device · ' + filter.Device,
              filter.Account && 'Account · ' + filter.Account,
              filter.Marked && 'Bookmarked',
              filter.Search && 'Search · ' + filter.Search,
              filter.From || filter.To ? 'Time range' : '',
            ]
              .filter(Boolean)
              .join('   /   ')}
          </span>
          <button
            className="link"
            onClick={() => {
              setQ('')
              reset()
            }}
          >
            Clear all <X />
          </button>
        </div>
      )}
      <div className="gridwrap" key={page.Number}>
        <table>
          <colgroup>
            <col className="when" />
            <col className="action" />
            <col />
            <col className="device" />
            <col className="flag" />
          </colgroup>
          <thead>
            <tr>
              <th aria-sort={filter.Ascending ? 'ascending' : 'descending'}>
                <button className="sort" onClick={() => update({ Ascending: !filter.Ascending })}>
                  Time ({zone()}) {filter.Ascending ? <ArrowUp /> : <ArrowDown />}
                </button>
              </th>
              <th>Activity</th>
              <th>Details</th>
              <th>Device</th>
              <th>
                <Bookmark size={17} />
              </th>
            </tr>
          </thead>
          <tbody>
            {page.Events.map((e, i) => (
              <tr
                key={e.ID}
                aria-selected={selected?.ID === e.ID}
                onClick={() => pick(e)}
                onKeyDown={(ev) => {
                  if (ev.target !== ev.currentTarget) return
                  if (ev.key === 'Enter' || ev.key === ' ') {
                    ev.preventDefault()
                    pick(e)
                  }
                  if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
                    ev.preventDefault()
                    const next = ev.key === 'ArrowDown' ? 1 : -1
                    if (page.Events[i + next]) {
                      pick(page.Events[i + next])
                      const sibling =
                        next === 1
                          ? ev.currentTarget.nextElementSibling
                          : ev.currentTarget.previousElementSibling
                      if (sibling instanceof HTMLElement) sibling.focus()
                    }
                  }
                }}
                tabIndex={0}
              >
                <td title={displayTime(e.Time)}>
                  <span className="day">{displayTime(e.Time).slice(0, 11)}</span>
                  {e.Time && clockISO(Date.parse(e.Time)).slice(11, 23)}
                </td>
                <td title={e.Activity}>
                  <div className="activity">
                    <Badge kind={e.Kind} />
                    <span>{e.Activity}</span>
                  </div>
                </td>
                <td title={e.Detail}>{e.Detail || '—'}</td>
                <td title={e.Device}>{e.Device || '—'}</td>
                <td>
                  <Star event={e} toggle={toggle} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!page.Events.length && (
          <div className="empty">
            <Search />
            <b>No matching events</b>
            <span>Try a wider time range or review coverage.</span>
            <button onClick={reset}>Reset view</button>
          </div>
        )}
      </div>
      <div className="paging line">
        <button disabled={page.Number <= 1} onClick={() => update({ Page: page.Number - 1 })}>
          <ChevronLeft /> Previous
        </button>
        <PageJump page={page} go={(Page) => update({ Page })} />
        <button disabled={page.Number >= page.Pages} onClick={() => update({ Page: page.Number + 1 })}>
          Next <ChevronRight />
        </button>
      </div>
    </section>
  )
}

// Indent without interpreting numeric values as JavaScript doubles.
function pretty(raw: string) {
  let depth = 0
  const line = () => '\n' + '  '.repeat(Math.min(32, depth))
  return raw.replace(/"(?:[^"\\]|\\.)*"|[\[\]{}:,]|\s+/g, (t) => {
    if (t.startsWith('"')) return t
    if (t === '[' || t === '{') {
      depth++
      return t + line()
    }
    if (t === ']' || t === '}') {
      depth--
      return line() + t
    }
    if (t === ',') return t + line()
    if (t === ':') return ': '
    return ''
  })
}

type InspectorProps = {
  event: Entry
  toggle: (e: Entry) => void
  close: () => void
  error: (s: string) => void
  annotate: () => void
  alert: () => void
}
export function Inspector({ event: e, toggle, close, error, annotate, alert }: InspectorProps) {
  const [raw, setRaw] = useState('')
  const [tab, setTab] = useState(false)
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    let valid = true
    setRaw('')
    setCopied(false)
    api
      .Raw(e.ID)
      .then((data) => {
        if (valid) setRaw(data)
      })
      .catch((ex) => error(message(ex)))
    return () => {
      valid = false
    }
  }, [e.ID, error])
  const data = raw ? JSON.parse(raw) : {}
  const parent = data.InitiatingProcessFileName ?? data.ParentProcessName
  const fields: [string, unknown][] = [
    ['Timestamp', e.Time ? displayTime(e.Time) + ' ' + zone() : 'Undated'],
    ['Device', e.Device],
    ['Account', e.Account],
    ['File name', data.FileName],
    ['Folder path', data.FolderPath],
    [
      'Parent process',
      parent && String(parent) + (data.InitiatingProcessId ? ' (PID ' + data.InitiatingProcessId + ')' : ''),
    ],
    ['Command line', data.ProcessCommandLine],
    ['Remote URL', data.RemoteUrl],
    ['Remote IP', data.RemoteIP],
    ['Remote port', data.RemotePort],
    ['Registry key', data.RegistryKey],
    ['Logon type', data.LogonType],
    ['Application', data.Application],
    [
      'Details',
      e.Detail &&
        ![data.FileName, e.Account, data.RemoteUrl, data.RemoteIP, data.RegistryKey].includes(e.Detail) &&
        e.Detail,
    ],
    ['Source', e.Source],
    ['Record', '#' + e.ID + (e.Duplicate ? ' · Exact repeat' : '')],
    ['SHA-256', e.SHA256],
  ]
  return (
    <aside className="panel inspector" aria-label="Event details">
      <div className="line">
        <h2>Event details</h2>
        <Star event={e} toggle={toggle} />
        <button className="icon" title="Close details" aria-label="Close details" onClick={close}>
          <X />
        </button>
      </div>
      <div className="tabs">
        {['Overview', 'Raw JSON'].map((v, i) => (
          <button key={v} aria-pressed={tab === !!i} onClick={() => setTab(!!i)}>
            {v}
          </button>
        ))}
      </div>
      <div className="inspect-body" key={e.ID}>
        <div className="inspector-actions">
          <button className="link" onClick={annotate}>
            <FilePenLine />
            {e.Note ? 'Edit note' : 'Add note'}
          </button>
          {e.AlertID && (
            <button className="link" onClick={alert}>
              View alert
            </button>
          )}
        </div>
        {e.Note && <p className="annotation">{e.Note}</p>}
        {tab ? (
          <>
            <button
              className="copy"
              disabled={!raw}
              onClick={() =>
                navigator.clipboard
                  .writeText(raw)
                  .then(() => setCopied(true))
                  .catch(() => error('Select the JSON and press Ctrl+C to copy it.'))
              }
            >
              {copied ? <Check /> : <Copy />}
              {copied ? 'Copied' : 'Copy JSON'}
            </button>
            <pre>{pretty(raw)}</pre>
          </>
        ) : (
          <>
            <h3>
              <Badge kind={e.Kind} />
              {e.Activity}
            </h3>
            <dl>
              {fields
                .filter(([, v]) => v !== undefined && v !== null && v !== '' && v !== false)
                .map(([k, v]) => (
                  <div key={k}>
                    <dt>{k}</dt>
                    <dd>{String(v)}</dd>
                  </div>
                ))}
            </dl>
          </>
        )}
      </div>
    </aside>
  )
}
