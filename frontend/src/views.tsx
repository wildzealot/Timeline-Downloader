import { Schedules } from './schedules'
import { RecoveryPanel, StreamPanel, type Recovery } from './recovery'
import './daily.css'
import { AccessHelp, CaseConnection, guideFor } from './access'
import { useState, useEffect, useMemo } from 'react'
import {
  ArrowRight,
  ArrowUpRight,
  Bookmark,
  CalendarClock,
  Download,
  FileText,
  FolderOpen,
  FolderLock,
  KeyRound,
  Network,
  NotebookPen,
  Play,
  RefreshCw,
  Save,
  Search,
  Trash2,
  Unplug,
} from 'lucide-react'
import {
  api,
  displayTime,
  zone,
  num,
  initial,
  localISO,
  inputDate,
  eventsLabel,
  message,
  type Filter,
  type Analysis,
  type Alert,
  type Entity,
  type Report,
  type Book,
  type Local,
  type DailyStatus,
} from './api'
import { countIssue } from './coverage'

type Common = { go: (f: Partial<Filter>) => void; fail: (e: unknown) => void }

export function Investigations({
  recoveries,
  refreshQueue,
  book,
  report,
  connected,
  go,
  fail,
  open,
  save,
  edit,
  remove,
  connect,
  resume,
  nextUpdate,
  manageDaily,
  schedule,
  disconnect,
  details,
}: Common & {
  recoveries: Recovery[]
  refreshQueue: () => void
  book: Book
  report: Report
  connected: string
  details: boolean
  open: (id: string) => void
  save: () => void
  edit: () => void
  remove: (n: string) => void
  connect: () => void
  manageDaily: (start: boolean, run: () => Promise<unknown>) => void
  nextUpdate: number
  schedule: (n: number) => void
  resume: (extend: boolean) => void
  disconnect: () => void
}) {
  const [jobs, setJobs] = useState<DailyStatus[]>([])
  const canUpdate = connected && !book.LiveIssue && (!book.Details || details)
  const [list, setList] = useState<Local[]>([])
  const [discard, ask] = useState('')
  const [stats, setStats] = useState<Analysis>()
  useEffect(() => {
    api.Library().then(setList).catch(fail)
    api.Analyze('', '', report.End).then(setStats).catch(fail)
  }, [report, fail])
  return (
    <div className="sheets">
      <section className="panel sheet">
        <h2>{book.Name || 'Current investigation'}</h2>
        <p>
          {eventsLabel(report.Rows)} · {num(report.Duplicates)} repeated · {report.Issues} incomplete sources
        </p>
        {report.Scope && <p>{report.Scope}</p>}
        <div className="actions">
          <button className="primary" onClick={save}>
            <Save />
            Save case
          </button>
          <button onClick={() => open('')}>
            <FolderOpen />
            Open case
          </button>
          <button onClick={edit}>
            <NotebookPen />
            Edit assessment
          </button>
        </div>
        <p className="quiet">
          Save notes, bookmarks, findings and searches in an encrypted .tdcase file. Reopen with this Windows
          account on this PC.
        </p>
        <h3>Review activity</h3>
        <div className="actions">
          <button onClick={() => go({ Marked: true })}>
            <Bookmark />
            {stats?.Bookmarks ?? 0} {stats?.Bookmarks === 1 ? 'bookmark' : 'bookmarks'}
          </button>
          <button onClick={() => go({ Noted: true })}>
            <FileText />
            {stats?.Notes ?? 0} {stats?.Notes === 1 ? 'note' : 'notes'}
          </button>
          <button onClick={() => go({})}>
            All events <ArrowRight />
          </button>
        </div>
        <h3>Saved searches</h3>
        {!Object.keys(book.Searches).length && (
          <p>Apply filters on the timeline and select Save view to come back to them.</p>
        )}
        {Object.entries(book.Searches).map(([n, f]) => (
          <div className="item" key={n}>
            <button className="link" onClick={() => go(f)}>
              <Search />
              {n}
            </button>
            <button className="icon" onClick={() => remove(n)} title={'Remove ' + n}>
              <Trash2 />
            </button>
          </div>
        ))}
        <h3>Microsoft connection</h3>
        <div className="actions">
          {connected ? (
            <>
              <span>{connected}</span>
              <button onClick={disconnect}>
                <Unplug />
                Disconnect
              </button>
            </>
          ) : (
            <button onClick={connect}>
              <KeyRound />
              Connect Microsoft
            </button>
          )}
        </div>
        {book.CanResume && !recoveries.some((j) => j.ID === report.RecoveryID) && (
          <>
            <CaseConnection book={book} connected={!!connected} />
            <p>
              {report.Paused
                ? 'This collection was paused. Verified windows will be skipped.'
                : report.Issues || countIssue(report)
                  ? 'Retry missing intervals and check the counts again. The app preserves saved evidence.'
                  : 'Extend this timeline from its last end time to now, or retry missing alert details.'}{' '}
              Workspace queries may incur charges.
            </p>
            {book.Details && !details && (!connected || !book.LiveIssue) && (
              <p>
                Reconnect with Graph alert details enabled. This case needs SecurityAlert.Read.All and
                SecurityIncident.Read.All.
              </p>
            )}
            <div className="actions">
              <button disabled={!canUpdate} onClick={() => resume(false)}>
                <Play />
                {report.Paused ? 'Resume collection' : 'Retry gaps'}
              </button>
              {!report.Paused && !report.Issues && !countIssue(report) && (
                <button disabled={!canUpdate} onClick={() => resume(true)}>
                  <RefreshCw />
                  Collect new activity
                </button>
              )}
            </div>
            {!report.Paused && !report.Issues && !countIssue(report) && (
              <>
                <label className="check">
                  <input
                    type="checkbox"
                    disabled={!canUpdate || Date.now() - report.End > 28 * 86400000}
                    checked={!!nextUpdate}
                    onChange={(e) => schedule(e.target.checked ? Date.now() + 86400000 : 0)}
                  />
                  Collect new activity daily while this case is open
                </label>
                <p className="quiet">
                  {nextUpdate ? 'Next update around ' + new Date(nextUpdate).toLocaleString() + '. ' : ''}
                  Updates use your active Microsoft account, leave 30 minutes for delayed events and save an
                  encrypted local snapshot. Closing the app, changing cases or disconnecting stops updates.
                  Very late events can be missed.
                </p>
                {Date.now() - report.End > 28 * 86400000 && (
                  <p>Collect new activity first to bring this case up to date.</p>
                )}
              </>
            )}
          </>
        )}
      </section>
      <section className="panel sheet">
        <RecoveryPanel jobs={recoveries} open={open} refresh={refreshQueue} />
        <Schedules
          changes={setJobs}
          action={manageDaily}
          connected={connected}
          book={book}
          details={details}
          report={report}
          open={open}
          foreground={!!nextUpdate}
        />
        <StreamPanel open={open} />
        <h2>Local snapshots</h2>
        <p>
          Live collections save encrypted checkpoints here. Open one to continue an interrupted collection.
          Save later edits separately.
        </p>
        {!list.filter((x) => !jobs.some((j) => j.ID + '.tdcase' === x.ID)).length && (
          <div className="blank">
            <FolderLock />
            <h3>No live collections yet</h3>
            <p>Completed and interrupted runs will appear here.</p>
          </div>
        )}
        {list
          .filter((x) => !jobs.some((j) => j.ID + '.tdcase' === x.ID))
          .map((x) => (
            <div className="item" key={x.ID}>
              {discard === x.ID ? (
                <>
                  <span>Delete this local snapshot permanently?</span>
                  <button onClick={() => ask('')}>Keep</button>
                  <button
                    className="danger"
                    onClick={() =>
                      api
                        .RemoveLocal(x.ID)
                        .then(() => {
                          setList(list.filter((row) => row.ID !== x.ID))
                          ask('')
                        })
                        .catch(fail)
                    }
                  >
                    Delete
                  </button>
                </>
              ) : (
                <>
                  <button className="link" title={x.ID} onClick={() => open(x.ID)}>
                    {displayTime(x.Time)} {zone()}
                  </button>
                  <small>{(x.Bytes / 1048576).toFixed(2)} MB</small>
                  <button className="icon" title="Delete snapshot" onClick={() => ask(x.ID)}>
                    <Trash2 />
                  </button>
                </>
              )}
            </div>
          ))}
      </section>
    </div>
  )
}

function severity(v: string) {
  return (
    <span className="severity" data-severity={v?.toLowerCase()}>
      {v || 'Unrated'}
    </span>
  )
}
export function Alerts({
  report,
  alerts,
  chosen,
  select,
  go,
  fail,
}: Common & { report: Report; alerts: Alert[]; chosen: string; select: (s: string) => void }) {
  const [q, set] = useState('')
  const [incidents, group] = useState(false)
  const list = alerts.filter((a) =>
    [a.ID, a.Title, a.Severity, a.Incident, a.IncidentID, a.Status, ...a.Evidence]
      .join(' ')
      .toLowerCase()
      .includes(q.toLowerCase()),
  )
  const active = list.find((a) => a.ID === chosen) || list[0]
  const related = active?.IncidentID ? alerts.filter((a) => a.IncidentID === active.IncidentID) : []
  const groups = new Map<string, Alert[]>()
  for (const a of list) {
    const id = incidents ? a.IncidentID || '' : a.ID
    groups.set(id, [...(groups.get(id) || []), a])
  }
  const t = active?.Time ? Date.parse(active.Time) : 0
  return (
    <div className="sheets alerts-view">
      <section className="panel sheet">
        <div className="actions">
          <h2>Alert evidence</h2>
          <span className="total">{num(alerts.length)}</span>
        </div>
        <input
          aria-label="Search alerts"
          placeholder="Search alerts, incidents or entities"
          type="search"
          value={q}
          onChange={(e) => set(e.target.value)}
        />
        <div className="tabs">
          <button aria-pressed={!incidents} onClick={() => group(false)}>
            Alerts
          </button>
          <button aria-pressed={incidents} onClick={() => group(true)}>
            By incident
          </button>
        </div>
        {!list.length && (
          <p>
            {q
              ? 'No matching alerts.'
              : 'No alert IDs in this timeline. Include alert evidence when collecting and check source coverage.'}
          </p>
        )}
        {[...groups.entries()].map(([key, rows]) => (
          <div key={key}>
            {incidents && (
              <h3>
                {key ? 'Incident ' + key : 'No linked incident'} · {rows.length}
              </h3>
            )}
            {rows.map((a) => (
              <button
                className="alert-row"
                key={a.ID}
                aria-pressed={active.ID === a.ID}
                onClick={() => select(a.ID)}
              >
                <span>{a.Title}</span>
                {severity(a.Severity)}
                <small>
                  {displayTime(a.Time)} {a.Time && zone()} · {a.Status || 'Status unavailable'}
                </small>
              </button>
            ))}
          </div>
        ))}
      </section>
      <section className="panel sheet">
        {active ? (
          <>
            <div className="actions">
              {severity(active.Severity)}
              <small>
                Alert {active.ID} · {active.Status || 'Status unavailable'}
              </small>
            </div>
            <h2>{active.Title}</h2>
            <p>{active.Description || 'No explanation was returned with this alert.'}</p>
            {active.Issue &&
              (guideFor(active.Issue) ? (
                <AccessHelp issues={[active.Issue]} />
              ) : (
                <p className="notice">{active.Issue}</p>
              ))}
            <div className="actions">
              <button
                className="primary"
                disabled={!t}
                onClick={() => go({ From: Math.max(1, t - 900000), To: t + 900000 })}
              >
                <CalendarClock />
                Surrounding activity · ±15 min
              </button>
              {report.Mode === 'Microsoft Graph' && (
                <button onClick={() => api.Portal('alerts', active.ID).catch(fail)}>
                  Open in Defender
                  <ArrowUpRight />
                </button>
              )}
            </div>
            <p className="quiet">
              Nearby activity includes all devices in this investigation. Time proximity alone does not
              establish a link.
            </p>
            <h3>{report.Mode === 'Microsoft Graph' ? 'Defender incident' : 'Incident in source data'}</h3>
            {active.IncidentID ? (
              <>
                <p>
                  #{active.IncidentID} · {active.Incident || 'Linked incident'}{' '}
                  {active.IncidentStatus && ' · ' + active.IncidentStatus}
                </p>
                {related
                  .filter((a) => a.ID !== active.ID)
                  .map((a) => (
                    <div className="item" key={a.ID}>
                      <button
                        className="link"
                        onClick={() => {
                          set('')
                          select(a.ID)
                        }}
                      >
                        {a.Title}
                        <ArrowRight />
                      </button>
                      {severity(a.Severity)}
                    </div>
                  ))}
                {report.Mode === 'Microsoft Graph' && (
                  <button
                    className="link"
                    onClick={() => api.Portal('incidents', active.IncidentID).catch(fail)}
                  >
                    Open incident in Defender
                    <ArrowUpRight />
                  </button>
                )}
              </>
            ) : (
              <p>No incident link supplied. Additional Graph permissions may be required.</p>
            )}
            <h3>Evidence and roles</h3>
            {active.Evidence.map((v, i) => (
              <p key={i}>{v}</p>
            ))}
            <div className="actions">
              {active.Records.map((id) => (
                <button key={id} onClick={() => go({ ID: id })}>
                  Record #{id}
                  <ArrowRight />
                </button>
              ))}
            </div>
            {!!active.Techniques?.length && (
              <>
                <h3>MITRE ATT&amp;CK</h3>
                <p>{active.Techniques.join(' · ')}</p>
              </>
            )}
            {active.RecommendedActions && (
              <>
                <h3>Provider guidance</h3>
                <p>{active.RecommendedActions}</p>
              </>
            )}
          </>
        ) : (
          <div className="blank">
            <p>Select an alert to inspect linked evidence.</p>
          </div>
        )}
      </section>
    </div>
  )
}

function tree(rows: Entity[]) {
  const byID = new Map(rows.map((row) => [row.ID, row]))
  const parent = new Map<number, Entity>()
  const children = new Map<number, Entity[]>()
  for (const r of rows) {
    const p = byID.get(r.ParentRecord)
    if (p) {
      parent.set(r.ID, p)
      children.set(p.ID, [...(children.get(p.ID) || []), r])
    }
  }
  const seen = new Set<number>()
  const out: { r: Entity; depth: number }[] = []
  function walk(r: Entity, depth: number) {
    if (seen.has(r.ID)) return
    seen.add(r.ID)
    out.push({ r, depth })
    for (const c of children.get(r.ID) || []) walk(c, depth + 1)
  }
  rows.forEach((r) => {
    if (!parent.has(r.ID)) walk(r, 0)
  })
  rows.forEach((r) => walk(r, 0))
  return out
}
export function Entities({ report, go, fail }: Common & { report: Report }) {
  const [kind, select] = useState('Devices')
  const [q, search] = useState('')
  const [cut, split] = useState(() =>
    report.End ? localISO(Math.floor((report.Start + report.End) / 2)) : '',
  )
  const [result, show] = useState<{ kind: string; q: string; pivot: number; value: Analysis }>()
  const pivot = inputDate(cut)
  const data =
    result?.kind === kind && result.q === q && Object.is(result.pivot, pivot) ? result.value : undefined
  const compare = kind === 'Compare'
  useEffect(() => {
    let alive = true
    show(undefined)
    const handle = setTimeout(
      () =>
        api
          .Analyze(kind, q, pivot)
          .then((v) => {
            if (alive) show({ kind, q, pivot, value: v })
          })
          .catch(fail),
      q ? 140 : 0,
    )
    return () => {
      alive = false
      clearTimeout(handle)
    }
  }, [kind, q, pivot, fail])
  const rows = useMemo(
    () =>
      kind === 'Processes'
        ? tree(data?.Entities || [])
        : (data?.Entities || []).map((r) => ({ r, depth: 0 })),
    [kind, data],
  )
  const high = Math.max(1, ...(data?.Comparison || []).map((c) => Math.max(c.Before, c.After)))
  return (
    <div className="panel sheet explorer">
      <div className="actions entity-tabs">
        {['Devices', 'Accounts', 'Files', 'Network', 'Processes', 'Compare'].map((k) => (
          <button
            key={k}
            aria-pressed={kind === k}
            className={kind === k ? 'active' : ''}
            onClick={() => {
              select(k)
              search('')
            }}
          >
            {k}
          </button>
        ))}
        {!compare && (
          <input
            aria-label="Filter entities"
            placeholder="Filter entities"
            type="search"
            value={q}
            onChange={(e) => search(e.target.value)}
          />
        )}
      </div>
      {compare ? (
        <>
          <h3>Activity before and after a time</h3>
          <p>
            Compare event counts across the full investigation. Undated records are excluded. Select a count
            to open its events.
          </p>
          <label>
            Split time (UTC)
            <input type="datetime-local" value={cut} onChange={(e) => split(e.target.value)} />
          </label>
          {!pivot || pivot <= report.Start || pivot >= report.End ? (
            <p>Choose a point inside the timeline.</p>
          ) : (
            <>
              <div className="compare">
                <b>Activity</b>
                <b>Before</b>
                <b>At or after</b>
                <b>Change</b>
              </div>
              {!data && <p role="status">Counting activity…</p>}
              {data?.Comparison.map((c) => (
                <div key={c.Kind} className="compare">
                  <span>{c.Kind}</span>
                  {[c.Before, c.After].map((n, i) => (
                    <button
                      key={i}
                      onClick={() => go({ Kind: c.Kind, ...(i ? { From: pivot } : { To: pivot }) })}
                    >
                      <i style={{ width: (100 * n) / high + '%' }} />
                      {num(n)}
                    </button>
                  ))}
                  <span>
                    {c.After > c.Before ? '+' : ''}
                    {num(c.After - c.Before)}
                  </span>
                </div>
              ))}
            </>
          )}
        </>
      ) : (
        <>
          <p>
            {kind === 'Processes'
              ? 'Indented processes share a device and matching unique process IDs. Where an exact parent is unavailable, the reported parent name is shown.'
              : 'These relationships were observed in the same record. Select a value to search across devices, or open a source record.'}
          </p>
          {data?.Limited && <p className="notice">Showing 1,000 results. Refine your search to see more.</p>}
          <div className="relations">
            <b>
              {kind === 'Processes'
                ? 'Process tree'
                : kind === 'Accounts'
                  ? 'Account'
                  : kind === 'Devices'
                    ? 'Device'
                    : 'Value'}
            </b>
            <b>{kind === 'Accounts' ? 'Device' : kind === 'Devices' ? 'Account' : 'Device / account'}</b>
            <b>{kind === 'Processes' ? 'Parent' : 'Events'}</b>
            <b>Record</b>
          </div>
          {rows.map(({ r, depth }) => (
            <div className="relations" key={r.ID}>
              <button
                style={{ paddingLeft: Math.min(9, depth) * 1.35 + 'rem' }}
                className="link"
                onClick={() =>
                  go(
                    kind === 'Devices'
                      ? { Device: r.Name }
                      : kind === 'Accounts'
                        ? { Account: r.Name }
                        : { Search: r.Name },
                  )
                }
              >
                {depth > 0 ? '↳ ' : ''}
                {r.Name}
              </button>
              <span>
                {kind === 'Accounts'
                  ? r.Device || '—'
                  : kind === 'Devices'
                    ? r.Account || '—'
                    : [r.Device, r.Account].filter(Boolean).join(' / ') || '—'}
              </span>
              <span>{kind === 'Processes' ? r.Parent || '—' : num(r.Count)}</span>
              <button className="link" onClick={() => go({ ID: r.ID })}>
                #{r.ID}
                <ArrowRight />
              </button>
            </div>
          ))}
          {!rows.length && (
            <div className="blank">
              <Network />
              <p>{data ? 'No matching observations.' : 'Reading records…'}</p>
            </div>
          )}
        </>
      )}
    </div>
  )
}

export function Reports({
  book,
  save,
  edit,
  report,
}: {
  book: Book
  save: (kind: string) => void
  edit: () => void
  report: Report
}) {
  return (
    <div className="sheets">
      <section className="panel sheet">
        <h2>Investigation assessment</h2>
        <p>{book.Name || 'Untitled investigation'}</p>
        <div className="assessment">
          {book.Findings ||
            'Record what happened, the potential impact, affected users, status and next steps. Cite record numbers for key observations.'}
        </div>
        <button onClick={edit}>
          <NotebookPen />
          Edit assessment
        </button>
        <h3>Report scope</h3>
        <p>{eventsLabel(report.Rows)} · Entire investigation · UTC</p>
        <p>All reports include coverage limitations. Timeline filters do not limit these files.</p>
      </section>
      <section className="panel sheet">
        <h2>Export a report</h2>
        {[
          [
            'executive',
            'Executive summary',
            'Impact assessment, scope, alert status and linked incidents. Printable HTML.',
          ],
          [
            'technical',
            'Technical report',
            'Full chronology, evidence references, analyst notes and gaps. Printable HTML.',
          ],
          [
            'evidence',
            'Evidence package',
            'ZIP with original record strings, annotations, provider responses, manifest, hashes and technical report.',
          ],
        ].map(([kind, title, info]) => (
          <div key={kind} className="report-row">
            <div>
              <h3>{title}</h3>
              <p>{info}</p>
            </div>
            <button
              aria-label={(kind === 'evidence' ? 'ZIP' : 'HTML') + ' · ' + title}
              onClick={() => save(kind)}
            >
              <Download />
              {kind === 'evidence' ? 'ZIP' : 'HTML'}
            </button>
          </div>
        ))}
        <p className="notice">
          These exports are unencrypted. Choose a protected destination and review sensitive data before
          sharing.
        </p>
      </section>
    </div>
  )
}
export function Editor({
  mode,
  note,
  book,
  filter,
  done,
  close,
  fail,
}: {
  mode: string
  note?: { ID: number; Note: string }
  book: Book
  filter: Filter
  done: () => void
  close: () => void
  fail: (s: string) => void
}) {
  const [name, title] = useState(mode === 'assessment' ? book.Name : '')
  const [value, text] = useState(mode === 'assessment' ? book.Findings : note?.Note || '')
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault()
        try {
          if (mode === 'assessment') await api.Assess(name, value)
          else if (mode === 'note' && note) await api.Note(note.ID, value)
          else await api.Search(name, { ...initial, ...filter }, false)
          done()
        } catch (ex) {
          fail(message(ex))
        }
      }}
    >
      {mode !== 'note' && (
        <label>
          {mode === 'assessment' ? 'Investigation title' : 'View name'}
          <input
            autoFocus
            required={mode === 'search'}
            maxLength={80}
            value={name}
            onChange={(e) => title(e.target.value)}
          />
        </label>
      )}
      {mode !== 'search' && (
        <label>
          {mode === 'assessment' ? 'Findings, impact and next steps' : 'Note for record #' + note?.ID}
          <textarea
            autoFocus={mode === 'note'}
            maxLength={mode === 'note' ? 4000 : 10000}
            rows={7}
            value={value}
            onChange={(e) => text(e.target.value)}
          />
        </label>
      )}
      <p>
        {mode === 'search' ? 'Find this search in Investigations. ' : ''}Changes stay separate from original
        records. Save the case to keep your edits after closing.
      </p>
      <footer>
        <button type="button" onClick={close}>
          Cancel
        </button>
        <button className="primary">Save {mode === 'search' ? 'view' : mode}</button>
      </footer>
    </form>
  )
}
