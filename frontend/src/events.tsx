import { useEffect, useState } from 'react'
import { TaskPanel } from './task'
import { EvidenceOverview, FieldBrowser } from './evidence'
import { missingCategory } from './coverage'
import {
  ShieldAlert,
  FilePenLine,
  ArrowDown,
  ArrowUp,
  Bookmark,
  Boxes,
  CalendarClock,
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
  categories,
  initial,
  message,
  num,
  displayTime,
  clockISO,
  zone,
  type Entry,
  type Inspection,
  type Page,
  type Filter,
  type Kind,
  type Report,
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
function Badge({ kind, task }: { kind: Kind; task?: boolean }) {
  const Icon = task && kind !== 'Alert' ? CalendarClock : icons[kind]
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
  report: Report
  coverage: () => void
  selected: Entry | undefined
  pick: (e: Entry) => void
  toggle: (e: Entry) => void
  filter: Filter
  update: (patch: Partial<Filter>) => void
  filters: () => void
  reset: () => void
}
export function Events({
  page,
  report,
  coverage,
  selected,
  pick,
  toggle,
  filter,
  update,
  filters,
  reset,
}: Props) {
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
  const kind = categories.find((k) => k === filter.Kind)
  const available = kind ? (report.CategoryCounts?.[kind] ?? 0) : report.Rows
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
                  <div className={e.TaskName || e.Context ? 'activity detailed-event' : 'activity'}>
                    <Badge kind={e.Kind} task={!!e.TaskName} />
                    <span>{e.Activity}</span>
                  </div>
                </td>
                <td title={[e.TaskName || e.Detail, e.TaskAction || e.Context].filter(Boolean).join('\n')}>
                  {e.TaskName || e.Context ? (
                    <div className="event-summary">
                      <strong>{e.TaskName || e.Detail || '—'}</strong>
                      <span>{e.TaskAction || e.Context}</span>
                    </div>
                  ) : (
                    e.Detail || '—'
                  )}
                </td>
                <td title={e.Device}>{e.Device || '—'}</td>
                <td>
                  <Star event={e} toggle={toggle} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!page.Events.length && (
          <div className="empty event-empty" role="status">
            <b>
              {kind && !available
                ? 'No ' + kind + ' events in this timeline'
                : 'No events match these filters'}
            </b>
            <span>
              {kind && !available
                ? missingCategory(report, kind)
                : available
                  ? 'The current filters hide ' +
                    num(available) +
                    (kind ? ' ' + kind : '') +
                    (available === 1 ? ' event.' : ' events.')
                  : 'Review the sources, targets and time range in Coverage.'}
            </span>
            <div className="line">
              {kind && available > 0 ? (
                <button onClick={() => update({ ...initial, Kind: kind })}>Show all {kind} events</button>
              ) : report.Rows > 0 ? (
                <button onClick={reset}>Show entire timeline</button>
              ) : null}
              <button className="link" onClick={coverage}>
                Review coverage
              </button>
            </div>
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
  hunt: (tab: string, id: number) => void
  alert: () => void
}
export function Inspector(props: InspectorProps) {
  return <InspectorHistory key={props.event.ID + ':' + props.event.SHA256} {...props} />
}

function InspectorHistory({ event, toggle, close, error, annotate, alert, hunt }: InspectorProps) {
  const [path, setPath] = useState<Entry[]>([])
  const [opening, setOpening] = useState(false)
  const e = path.at(-1) ?? event
  const previous = path.length ? (path.at(-2) ?? event) : null
  const [loaded, setLoaded] = useState<{ id: number; value: Inspection }>()
  const evidence = loaded?.id === e.ID ? loaded.value : undefined
  const raw = evidence?.Raw ?? ''
  const task = evidence?.Task
  const [tab, setTab] = useState(0)
  const [copied, setCopied] = useState(false)
  const [failure, setFailure] = useState('')
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    let valid = true
    setCopied(false)
    setFailure('')
    api
      .Inspect(e.ID)
      .then((value) => {
        if (valid) setLoaded({ id: e.ID, value })
      })
      .catch((ex) => {
        if (valid) setFailure(message(ex))
      })
    return () => {
      valid = false
    }
  }, [e.ID, attempt])

  const relatedID = evidence?.RelatedID
  const canOpen = relatedID && relatedID !== event.ID && !path.some((item) => item.ID === relatedID)
  async function openRelated() {
    if (!canOpen || opening) return
    setOpening(true)
    try {
      const row = (await api.Query({ ...initial, ID: relatedID, Size: 1 })).Events[0]
      if (row?.ID !== relatedID) throw new Error('The related process is no longer available.')
      setTab(0)
      setPath([...path, row])
    } catch (ex) {
      error(message(ex))
    } finally {
      setOpening(false)
    }
  }
  return (
    <aside className="panel inspector" aria-label="Event details">
      <div className="line">
        <h2>{previous ? 'Linked process #' + e.ID : 'Event details'}</h2>
        {!previous && <Star event={e} toggle={toggle} />}
        <button className="icon" title="Close details" aria-label="Close details" onClick={close}>
          <X />
        </button>
      </div>
      <div className="tabs">
        {['Overview', 'Fields', 'Raw JSON'].map((v, i) => (
          <button key={v} aria-pressed={tab === i} onClick={() => setTab(i)}>
            {v}
          </button>
        ))}
      </div>
      <div className="inspect-body" key={e.ID + ':' + tab}>
        <div className="inspector-actions">
          {previous ? (
            <button
              className="link"
              disabled={opening}
              onClick={() => {
                setTab(0)
                setPath(path.slice(0, -1))
              }}
            >
              <ChevronLeft /> Back to event #{previous.ID}
            </button>
          ) : (
            <button className="link" onClick={annotate}>
              <FilePenLine />
              {e.Note ? 'Edit note' : 'Add note'}
            </button>
          )}
          {!previous && e.AlertID && (
            <button className="link" onClick={alert}>
              View alert
            </button>
          )}
        </div>
        <div className="hunt-pivots">
          <button className="link" onClick={() => hunt('chain', e.ID)}>
            Trace activity
          </button>
          {e.Kind === 'Process' && (
            <button className="link" onClick={() => hunt('network', e.ID)}>
              Connections
            </button>
          )}
        </div>
        {e.Note && <p className="annotation">{e.Note}</p>}
        {failure ? (
          <div role="alert">
            <p>{failure}</p>
            <button onClick={() => setAttempt(attempt + 1)}>Retry</button>
          </div>
        ) : tab === 2 ? (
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
        ) : !evidence ? (
          <p role="status">Loading event…</p>
        ) : tab === 1 ? (
          <FieldBrowser fields={evidence.Fields} />
        ) : (
          <>
            <h3>
              <Badge kind={e.Kind} task={!!e.TaskName} />
              <span>
                {e.Activity}
                <small className="event-subject">{[e.Account, e.Device].filter(Boolean).join(' · ')}</small>
              </span>
            </h3>
            {task && <TaskPanel task={task} error={error} />}
            <EvidenceOverview
              entry={e}
              evidence={evidence}
              error={error}
              onRelated={canOpen ? openRelated : undefined}
              opening={opening}
            />
          </>
        )}
      </div>
    </aside>
  )
}
