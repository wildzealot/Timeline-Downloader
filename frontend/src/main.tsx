import { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  ChartGantt,
  Crosshair,
  BookOpen,
  CalendarRange,
  FileText,
  Save,
  ShieldAlert,
  Waypoints,
  Settings2,
  Search,
  ChartNoAxesColumnIncreasing,
  CircleHelp,
  Download,
  Folder,
  Plus,
  ListChecks,
  X,
} from 'lucide-react'
import {
  api,
  initial,
  message,
  range,
  type Filter,
  type Page,
  type Progress,
  type Assessment,
  type Alert,
  type Book,
  type Report,
} from './api'
import { Chart } from './chart'
import { countIssue, graphThrottled, onlyCategory } from './coverage'
import { Events, Inspector } from './events'
import { Collection } from './collection'
import { Readiness } from './readiness'
import { Busy, Coverage, ExportForm, FilterForm, Help, Modal } from './dialogs'
import './styles.css'
import './dialogs.css'
import './work.css'
import './readiness.css'
import { Investigations, Alerts, Entities, Reports, Editor } from './views'
import { Hunting, useHuntNotices } from './hunts'
import { useRecoveries, type Recovery } from './recovery'
import { Transfer } from './transfer'

const titles = {
  settings: 'Display & privacy',
  search: 'Save current view',
  note: 'Investigator note',
  assessment: 'Investigation assessment',
  connect: 'Microsoft connection',
  coverage: 'Coverage',
  export: 'Export events',
  collection: 'New collection',
  recheck: 'Review full device collection',
  recover: 'Connect and retry gaps',
  filters: 'Filter events',
  help: 'Help & about',
  replace: 'Replace timeline?',
  busy: 'Working',
  error: 'Unable to finish',
}
type Dialog = keyof typeof titles
const sections = [
  'Investigations',
  'Collect',
  'Timeline',
  'Alerts & incidents',
  'Threat Hunting',
  'Entities',
  'Reports',
  'Readiness',
]
const icons = [BookOpen, Plus, CalendarRange, ShieldAlert, Crosshair, Waypoints, FileText, ListChecks]
function App() {
  const [view, navigate] = useState('Timeline')
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [active, selectAlert] = useState('')
  const [book, setBook] = useState<Book>({
    Name: '',
    Findings: '',
    Searches: {},
    CanResume: false,
    CaseMethod: '',
    LiveIssue: '',
    Details: false,
  })
  const [details, setDetails] = useState(false)
  const [assessment, assess] = useState<Assessment>()
  const [longHistory, checkHistory] = useState(false)
  const [dirty, change] = useState(false)
  const [options, setOptions] = useState(() => ({
    dark: localStorage.getItem('dark') === 'true',
    local: localStorage.getItem('local') === 'true',
    dense: localStorage.getItem('dense') === 'true',
  }))
  useEffect(() => {
    document.documentElement.dataset.theme = options.dark ? 'dark' : 'light'
    document.documentElement.classList.toggle('dense', options.dense)
  }, [options])
  function option(k: keyof typeof options) {
    localStorage.setItem(k, String(!options[k]))
    setOptions({ ...options, [k]: !options[k] })
  }
  const [report, setReport] = useState<Report>()
  const [page, setPage] = useState<Page>()
  const [filter, setFilter] = useState(initial)
  const [chosen, choose] = useState<number | null>(null)
  const [visible, show] = useState(true)
  const [dialog, setDialog] = useState<Dialog>()
  const [problem, error] = useState('')
  const [toast, notify] = useState('')
  const [huntJump, jump] = useState<{ Tab: string; Anchor: number }>()
  const [huntCount, setHuntCount] = useState(0)
  useHuntNotices(notify)
  const [nextUpdate, schedule] = useState(0)
  const [connected, connection] = useState('')
  const [recoveries, refreshQueue, queueUnavailable, missing] = useRecoveries(report, connected, notify)
  const [receipt, setReceipt] = useState<Recovery>()
  const [updating, setUpdating] = useState(false)
  const [syncIssue, setSyncIssue] = useState('')
  const applying = useRef(false)
  const rejectedUpdate = useRef('')
  const dailyPending = useRef(false)
  const currentJob = recoveries.find((j) => j.ID === report?.RecoveryID)
  const backgroundJob = recoveries.find((j) => ['Collecting', 'Waiting', 'Reconnect'].includes(j.State))
  const transfer = report?.RecoveryID ? currentJob : (backgroundJob ?? receipt)
  const statusIssue = queueUnavailable
    ? 'Cannot read local recovery status. Checking again automatically.'
    : syncIssue
  const showTransfer = !!(report?.RecoveryID || transfer || statusIssue)
  const [progress, setProgress] = useState<Progress | null>(null)
  const [task, setTask] = useState('')
  const [replacement, setReplacement] = useState('import')
  const [draftDevices, setDraftDevices] = useState('')
  const [refresh, reload] = useState(0)
  const last = useRef(0)
  const open = useCallback((name?: Dialog) => {
    if (name !== 'recheck') setDraftDevices('')
    checkHistory(false)
    error('')
    setDialog(name)
  }, [])
  const close = () => open()
  const fail = useCallback((ex: unknown) => {
    error(message(ex))
    setDialog('error')
  }, [])
  const update = useCallback((patch: Partial<Filter>) => {
    choose(null)
    setFilter((f) => ({ ...f, Page: 1, ...patch }))
  }, [])
  const reset = () => update(initial)
  const loading = useRef(false)
  async function run<T>(label: string, fn: () => Promise<T>, done: (r: T) => void) {
    if (loading.current) return
    loading.current = true
    setTask(label)
    setProgress(null)
    open('busy')
    try {
      const result = await fn()
      close()
      done(result)
    } catch (ex) {
      if (message(ex).includes('context canceled')) {
        close()
        notify('Canceled. Your timeline is unchanged.')
      } else if (message(ex).includes('collection paused.')) {
        close()
        navigate('Investigations')
        reload((n) => n + 1)
        notify('Paused. Open the newest local snapshot to continue.')
      } else fail(ex)
    } finally {
      loading.current = false
    }
  }
  function load(label: string, fn: () => Promise<Report>, daily = false) {
    void run(label, fn, (r) => {
      if (!r.Mode) return
      last.current++
      setPage(undefined)
      jump(undefined)
      setReceipt(undefined)
      rejectedUpdate.current = ''
      setSyncIssue('')
      dailyPending.current = daily && !!r.RecoveryID
      setReport(r)
      schedule(
        daily && !r.Issues && !r.Paused && !countIssue(r) && Date.now() - r.End <= 28 * 86400000
          ? Date.now() + 86400000
          : 0,
      )
      if (daily && !r.RecoveryID && (r.Issues || r.Paused || countIssue(r)))
        notify('Daily updates are off. Review incomplete intervals first.')
      navigate('Timeline')
      change(false)
      selectAlert('')
      setAlerts([])
      api.Notebook().then(setBook).catch(fail)
      api.Alerts().then(setAlerts).catch(fail)
      reset()
      show(true)
      if (r.Mode !== 'Sample data') open('coverage')
    })
  }
  function replace(action: string) {
    if (action === 'sample') load('Opening sample data', () => api.Sample())
    else if (action === 'import') load('Importing files', () => api.ImportFiles())
    else load('Opening investigation', () => api.OpenCase(action.slice(5)))
  }
  function retryGaps() {
    load('Resuming collection', () => api.Resume(false))
  }
  function confirm(action: string) {
    if (report?.Mode === 'Sample data' && !dirty) {
      if (action === 'sample') close()
      else replace(action)
    } else {
      setReplacement(action)
      open('replace')
    }
  }
  function documentFile(kind: string) {
    void run(
      kind === 'case' ? 'Saving investigation' : 'Generating report',
      () => api.Document(kind),
      (s) => {
        if (s) {
          if (kind === 'case') change(false)
          notify(s)
        }
      },
    )
  }
  function go(f: Partial<Filter>) {
    update({ ...initial, ...f })
    if (f.ID) choose(f.ID)
    show(true)
    navigate('Timeline')
  }
  function edited() {
    close()
    change(true)
    reload((n) => n + 1)
    api.Notebook().then(setBook).catch(fail)
    notify('Updated. Save the case to keep your changes.')
  }
  async function disconnect() {
    try {
      await api.Disconnect()
    } catch (ex) {
      fail(ex)
    }
    schedule(0)
    dailyPending.current = false
    connection('')
    assess(undefined)
    setDetails(false)
  }
  function save(format: string, all: boolean) {
    void run(
      'Saving export',
      () => api.Export(format, all ? initial : filter),
      (s) => {
        if (s) notify(s)
      },
    )
  }
  useEffect(() => {
    if (!api) {
      fail('Open Timeline Downloader from its Windows executable.')
      return
    }
    if (screen.availWidth < 1480 || screen.availHeight < 970) window.runtime.WindowMaximise?.()
    const off = window.runtime.EventsOn('progress', setProgress)
    replace('sample')
    return off
  }, [])
  useEffect(() => {
    if (!report) return
    const id = ++last.current
    api
      .Query(filter)
      .then((p) => {
        if (id === last.current) setPage(p)
      })
      .catch((ex) => {
        if (id === last.current) fail(ex)
      })
  }, [report, filter, refresh, fail])
  useEffect(() => {
    if (!toast) return
    const t = setTimeout(() => notify(''), 5500)
    return () => clearTimeout(t)
  }, [toast])
  useEffect(() => {
    if (missing && report?.RecoveryID === missing) {
      setReport({ ...report, RecoveryID: undefined })
      setSyncIssue('')
      dailyPending.current = false
      notify('Automatic recovery is no longer queued. Saved events are still available.')
    }
  }, [missing, report])
  // Keep the active view, filters and selection. An open note, export or other
  // dialog must finish before the backend can atomically swap the evidence.
  useEffect(() => {
    if (
      !currentJob?.UpdateAvailable ||
      loading.current ||
      applying.current ||
      queueUnavailable ||
      (dialog && dialog !== 'coverage')
    )
      return
    const id = currentJob.ID
    const revision = id + '/' + currentJob.Updated
    if (revision === rejectedUpdate.current) return
    applying.current = true
    setSyncIssue('')
    setUpdating(true)
    api
      .SyncRecovery(id)
      .then((next) => {
        if (!next) return
        last.current++
        setSyncIssue('')
        setReport((previous) => (previous?.RecoveryID === id ? next : previous))
        if (!next.RecoveryID) {
          setReceipt({ ...currentJob, UpdateAvailable: false })
          if (dailyPending.current && connected && !next.Issues && !next.Paused && !countIssue(next))
            schedule(Date.now() + 86400000)
          dailyPending.current = false
        }
        api.Alerts().then(setAlerts).catch(fail)
        api.Notebook().then(setBook).catch(fail)
        reload((n) => n + 1)
        refreshQueue()
      })
      .catch((ex) => {
        rejectedUpdate.current = revision
        setSyncIssue(message(ex))
      })
      .finally(() => {
        applying.current = false
        setUpdating(false)
      })
  }, [currentJob, dialog, queueUnavailable, connected, refreshQueue, fail])
  // Only the selected live case is eligible for an automatic update.
  // Defer while editing or using another desktop operation.
  useEffect(() => {
    if (!connected) {
      schedule(0)
      return
    }
    if (!nextUpdate || dialog || !report) return
    const timer = setTimeout(
      () => {
        if (loading.current) return
        schedule(0)
        void run(
          'Updating collection',
          () => api.Refresh(),
          (r) => {
            if (!r.Mode) return
            setReceipt(undefined)
            dailyPending.current = !!r.RecoveryID
            setReport(r)
            last.current++
            api.Notebook().then(setBook).catch(fail)
            api.Alerts().then(setAlerts).catch(fail)
            if (r.Issues || r.Paused || countIssue(r)) {
              open('coverage')
              if (!r.RecoveryID) notify('Automatic updates stopped. Check coverage before continuing.')
            } else {
              schedule(Date.now() + 86400000)
              notify(
                'Saved the updated snapshot. Added ' + (r.Rows - report.Rows).toLocaleString() + ' records.',
              )
            }
          },
        )
      },
      Math.max(0, nextUpdate - Date.now()),
    )
    return () => clearTimeout(timer)
  }, [nextUpdate, connected, dialog, report])
  const [narrow, compact] = useState(() => window.innerWidth <= 900)
  useEffect(() => {
    const watch = matchMedia('(max-width: 900px)')
    const change = () => compact(watch.matches)
    watch.addEventListener('change', change)
    return () => watch.removeEventListener('change', change)
  }, [])
  const selected =
    visible && (!narrow || chosen !== null)
      ? (page?.Events.find((e) => e.ID === chosen) ?? page?.Events[0])
      : undefined
  async function toggle(e: import('./api').Entry) {
    try {
      await api.Mark(e.ID, !e.Bookmarked)
      change(true)
      reload((n) => n + 1)
    } catch (ex) {
      fail(ex)
    }
  }
  const warn = !!(
    (report && onlyCategory(report)) ||
    report?.Paused ||
    (report?.Warnings?.length || 0) > 1 ||
    report?.Issues ||
    (report && countIssue(report)) ||
    report?.Undated ||
    report?.Skipped ||
    report?.Unmatched?.length
  )
  const reconnecting = dialog === 'connect' || dialog === 'recover'
  const collecting = dialog === 'collection' || dialog === 'recheck' || reconnecting
  const inspectQueue = () => {
    close()
    navigate('Investigations')
  }
  const status = showTransfer ? (
    <Transfer
      job={transfer}
      background={!!transfer && !report?.RecoveryID && transfer !== receipt}
      limited={!!(report?.RecoveryID && graphThrottled(report))}
      reconnect={transfer?.State === 'Reconnect' ? () => open('connect') : undefined}
      problem={statusIssue}
      updating={updating}
      investigate={view === 'Investigations' && !dialog ? undefined : inspectQueue}
    />
  ) : null
  return (
    <>
      <header>
        <div className="brand">
          <ChartGantt />
          Timeline Downloader
        </div>
        <button disabled={!report} onClick={() => documentFile('case')} title="Save current investigation">
          <Save />
          Save case{dirty ? ' *' : ''}
        </button>
        <button disabled={!report} onClick={() => confirm('import')}>
          <Folder />
          Import files
        </button>
        <button disabled={!report} className="primary" onClick={() => open('collection')}>
          <Plus />
          New collection
        </button>
        <span className="divider" />
        <button
          className="icon"
          title="Display & privacy"
          aria-label="Display & privacy"
          onClick={() => open('settings')}
        >
          <Settings2 />
        </button>
        <button className="icon" title="Help & about" aria-label="Help & about" onClick={() => open('help')}>
          <CircleHelp />
        </button>
      </header>
      <nav aria-label="Workspaces">
        {sections.map((name, i) => {
          const Icon = icons[i]
          return (
            <button
              key={name}
              aria-current={name === view ? 'page' : undefined}
              disabled={!report}
              onClick={() => {
                if (name === 'Collect') {
                  open('collection')
                  return
                }
                navigate(name)
              }}
            >
              <Icon />
              {name}
              {i === 3 && alerts.length > 0 && <span>{alerts.length}</span>}
              {name === 'Threat Hunting' && huntCount > 0 && <span>{huntCount}</span>}
              {name === 'Investigations' && recoveries.length > 0 && <span>{recoveries.length}</span>}
            </button>
          )
        })}
      </nav>
      {report && page && (
        <main className={view === 'Timeline' ? 'timeline' : 'other'}>
          <div className="heading line">
            <div>
              <div className="line">
                <h1>{view === 'Timeline' ? 'Event timeline' : view}</h1>
                {view !== 'Readiness' && (
                  <span className={'tag ' + (report.Mode === 'Sample data' ? 'sample' : '')}>
                    {report.Mode}
                  </span>
                )}
                {nextUpdate > 0 && (
                  <button
                    className="link update-indicator"
                    title="Manage automatic updates"
                    onClick={() => navigate('Investigations')}
                  >
                    Daily updates on
                  </button>
                )}
              </div>
              <p>
                {view === 'Readiness' ? (
                  'Check your PC, Microsoft access and available history.'
                ) : (
                  <>
                    {book.Name && <>{book.Name} · </>}
                    {range(report.Start, report.End)}
                  </>
                )}
              </p>
            </div>
            {view === 'Timeline' && (
              <button onClick={() => open('search')}>
                <Search />
                Save view
              </button>
            )}
            {view !== 'Readiness' && (
              <>
                <button className={warn ? 'attention' : ''} onClick={() => open('coverage')}>
                  <ChartNoAxesColumnIncreasing />
                  Coverage
                  {report.Comparison?.State === 'Recovering' && report.RecoveryID
                    ? ' · Recovering'
                    : warn
                      ? ' · Review'
                      : report.Comparison?.State === 'Complete'
                        ? ' · Complete'
                        : ''}
                </button>
                <button onClick={() => open('export')} disabled={!report.Rows}>
                  <Download />
                  Export
                </button>
              </>
            )}
          </div>
          {status}
          {view === 'Readiness' && (
            <Readiness
              connected={connected}
              setup={() => open('collection')}
              assessment={assessment}
              history={() => {
                open('collection')
                checkHistory(true)
              }}
              open={() => navigate('Investigations')}
              help={() => open('help')}
            />
          )}

          {view === 'Investigations' && (
            <Investigations
              recoveries={recoveries}
              refreshQueue={refreshQueue}
              key={refresh}
              nextUpdate={nextUpdate}
              manageDaily={(start, call) =>
                void run(start ? 'Creating Windows schedule' : 'Stopping daily updates', call, () => {
                  reload((n) => n + 1)
                  notify(
                    start
                      ? 'Windows schedule created. The encrypted copy will update separately.'
                      : 'Schedule removed. The latest snapshot is in Investigations.',
                  )
                })
              }
              schedule={schedule}
              go={go}
              fail={fail}
              connected={connected}
              book={book}
              report={report}
              details={details}
              open={(id) => confirm('case:' + id)}
              save={() => documentFile('case')}
              edit={() => open('assessment')}
              remove={(name) => api.Search(name, initial, true).then(edited).catch(fail)}
              connect={() => open('connect')}
              disconnect={disconnect}
              resume={(extend) =>
                load(extend ? 'Extending collection' : 'Resuming collection', () => api.Resume(extend))
              }
            />
          )}
          {view === 'Alerts & incidents' && (
            <Alerts
              report={report}
              go={go}
              fail={fail}
              alerts={alerts}
              chosen={active}
              select={selectAlert}
            />
          )}
          {view === 'Entities' && <Entities go={go} fail={fail} report={report} />}
          <Hunting
            visible={view === 'Threat Hunting'}
            jump={huntJump}
            report={report}
            connected={!!connected}
            go={(id) => go({ ID: id })}
            fail={fail}
            edited={() => change(true)}
            run={run}
            count={setHuntCount}
            exportMatches={() => save('matches', true)}
            connect={() => open('connect')}
            schedules={() => navigate('Investigations')}
            coverage={() => open('coverage')}
          />
          {view === 'Reports' && (
            <Reports book={book} save={documentFile} edit={() => open('assessment')} report={report} />
          )}
          {view === 'Timeline' && (
            <>
              <Chart page={page} report={report} filter={filter} update={update} />
              <div className={'workspace ' + (selected ? 'split' : '')}>
                <Events
                  page={page}
                  report={report}
                  coverage={() => open('coverage')}
                  selected={selected}
                  pick={(e) => {
                    choose(e.ID)
                    show(true)
                  }}
                  toggle={toggle}
                  filter={filter}
                  update={update}
                  filters={() => open('filters')}
                  reset={reset}
                />
                {selected && (
                  <Inspector
                    hunt={(Tab, Anchor) => {
                      jump({ Tab, Anchor })
                      navigate('Threat Hunting')
                    }}
                    annotate={() => open('note')}
                    alert={() => {
                      selectAlert(selected.AlertID)
                      navigate('Alerts & incidents')
                    }}
                    event={selected}
                    toggle={toggle}
                    close={() => show(false)}
                    error={notify}
                  />
                )}
              </div>
            </>
          )}
        </main>
      )}
      {dialog && (
        <Modal
          key={dialog}
          title={dialog === 'busy' ? task : titles[dialog]}
          problem={problem}
          close={
            dialog === 'busy'
              ? undefined
              : () => {
                  if (collecting) void api.Cancel()
                  close()
                }
          }
        >
          {dialog === 'busy' && <Busy progress={progress} collection={/ollect/.test(task)} />}
          {dialog === 'replace' && (
            <>
              <p>
                Opening{' '}
                {replacement === 'sample'
                  ? 'sample data'
                  : replacement === 'import'
                    ? 'new files'
                    : 'another investigation'}{' '}
                clears the current timeline and its bookmarks. Save any work you want to keep first.
              </p>
              <footer>
                <button onClick={close}>Cancel</button>
                <button className="primary" onClick={() => replace(replacement)}>
                  Continue
                </button>
              </footer>
            </>
          )}
          {(dialog === 'note' || dialog === 'assessment' || dialog === 'search') && (
            <Editor
              mode={dialog}
              note={selected}
              book={book}
              filter={filter}
              done={edited}
              close={close}
              fail={error}
            />
          )}
          {dialog === 'settings' && (
            <>
              <h3>Workspace</h3>
              {(['dark', 'dense', 'local'] as const).map((k, i) => (
                <label className="check" key={k}>
                  <input type="checkbox" checked={options[k]} onChange={() => option(k)} />
                  {['Dark appearance', 'Compact event rows', 'Show timeline in local time'][i]}
                </label>
              ))}
              <p>
                Collection boundaries, time filters, reports and raw records always use UTC. Local time uses
                the Windows time zone.
              </p>
              <h3>Connection</h3>
              <p>{connected || 'No account connected'}</p>
              {connected && <button onClick={disconnect}>Disconnect</button>}
              <button
                onClick={() => {
                  localStorage.removeItem('directory')
                  localStorage.removeItem('application')
                  close()
                  notify('Saved registration IDs cleared.')
                }}
              >
                Forget saved IDs
              </button>
              <footer>
                <button onClick={close} className="primary">
                  Done
                </button>
              </footer>
            </>
          )}
          {collecting && report && (
            <Collection
              draftDevices={dialog === 'recheck' ? draftDevices : undefined}
              connected={connected}
              details={details}
              setDetails={setDetails}
              signOnly={reconnecting}
              afterConnect={dialog === 'recover' ? retryGaps : undefined}
              caseMethod={reconnecting ? book.CaseMethod : ''}
              preferred={reconnecting && book.Details}
              setConnected={(user) => {
                api.Notebook().then(setBook).catch(fail)
                assess(undefined)
                connection(user)
              }}
              assess={assess}
              longHistory={longHistory}
              error={error}
              report={report}
              close={close}
              start={(scope, copy, daily) => load('Collecting events', () => api.Collect(scope, copy), daily)}
            />
          )}
          {dialog === 'coverage' && report && (
            <Coverage
              report={report}
              status={status}
              details={details}
              retry={() => (connected ? retryGaps() : open('recover'))}
              investigate={() => {
                close()
                navigate('Investigations')
              }}
              prepare={() =>
                void run(
                  'Checking imported devices',
                  () => api.ImportedDevices(),
                  (devices) => {
                    setDraftDevices(devices.join('\n'))
                    open('recheck')
                  },
                )
              }
              showCategory={(Kind) => {
                close()
                go({ Kind })
              }}
              alerts={alerts}
              save={() => save('json', true)}
              connected={!!connected}
              book={book}
              compare={() =>
                void run(
                  'Comparing daily counts',
                  () => api.CompareCounts(),
                  (r) => {
                    setReport(r)
                    change(true)
                    open('coverage')
                  },
                )
              }
            />
          )}
          {dialog === 'filters' && (
            <FilterForm
              filter={filter}
              apply={(f) => {
                update(f)
                close()
              }}
            />
          )}
          {dialog === 'export' && report && page && (
            <ExportForm count={page.Total} report={report} save={save} />
          )}
          {dialog === 'help' && (
            <Help connected={connected} disconnect={disconnect} sample={() => confirm('sample')} />
          )}
        </Modal>
      )}
      {toast && (
        <div className="toast" role="status">
          {toast}
          <button aria-label="Dismiss" className="icon" onClick={() => notify('')}>
            <X />
          </button>
        </div>
      )}
    </>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
