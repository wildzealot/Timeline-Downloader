import { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { AudioLines, ChartNoAxesColumnIncreasing, CircleHelp, Download, Folder, Plus, X } from 'lucide-react'
import { api, initial, message, range, type Filter, type Page, type Progress, type Report } from './api'
import { Chart } from './chart'
import { Events, Inspector } from './events'
import { Collection } from './collection'
import { Busy, Coverage, ExportForm, FilterForm, Help, Modal } from './dialogs'
import './styles.css'
import './dialogs.css'

const titles = {
  coverage: 'Coverage',
  export: 'Export events',
  collection: 'New collection',
  filters: 'Filter events',
  help: 'Help & about',
  replace: 'Replace timeline?',
  busy: 'Working',
  error: 'Unable to finish',
}
type Dialog = keyof typeof titles
function App() {
  const [report, setReport] = useState<Report>()
  const [page, setPage] = useState<Page>()
  const [filter, setFilter] = useState(initial)
  const [chosen, choose] = useState<number | null>(null)
  const [visible, show] = useState(true)
  const [dialog, setDialog] = useState<Dialog>()
  const [problem, error] = useState('')
  const [toast, notify] = useState('')
  const [connected, connection] = useState('')
  const [progress, setProgress] = useState<Progress | null>(null)
  const [task, setTask] = useState('')
  const [replacement, setReplacement] = useState<'sample' | 'import'>('import')
  const [refresh, reload] = useState(0)
  const last = useRef(0)
  const open = useCallback((name?: Dialog) => {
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
      } else fail(ex)
    } finally {
      loading.current = false
    }
  }
  function load(label: string, fn: () => Promise<Report>) {
    void run(label, fn, (r) => {
      if (!r.Mode) return
      last.current++
      setPage(undefined)
      setReport(r)
      reset()
      show(true)
      if (r.Mode !== 'Sample data') open('coverage')
    })
  }
  function replace(action: 'sample' | 'import') {
    if (action === 'sample') load('Opening sample data', () => api.Sample())
    else load('Importing files', () => api.ImportFiles())
  }
  function confirm(action: 'sample' | 'import') {
    if (report?.Mode === 'Sample data') {
      if (action === 'sample') close()
      else replace(action)
    } else {
      setReplacement(action)
      open('replace')
    }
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
      reload((n) => n + 1)
    } catch (ex) {
      fail(ex)
    }
  }
  const warn = !!(report?.Issues || report?.Undated || report?.Skipped || report?.Unmatched?.length)
  return (
    <>
      <header>
        <div className="brand">
          <AudioLines />
          Timeline Downloader
        </div>
        <button disabled={!report} onClick={() => confirm('import')}>
          <Folder />
          Import files
        </button>
        <button disabled={!report} className="primary" onClick={() => open('collection')}>
          <Plus />
          New collection
        </button>
        <span className="divider" />
        <button className="icon" title="Help & about" aria-label="Help & about" onClick={() => open('help')}>
          <CircleHelp />
        </button>
      </header>
      {report && page && (
        <main>
          <div className="heading line">
            <div>
              <div className="line">
                <h1>Event timeline</h1>
                <span className={'tag ' + (report.Mode === 'Sample data' ? 'sample' : '')}>
                  {report.Mode}
                </span>
              </div>
              <p>{range(report.Start, report.End)}</p>
            </div>
            <button className={warn ? 'attention' : ''} onClick={() => open('coverage')}>
              <ChartNoAxesColumnIncreasing />
              Coverage{warn ? ' · Review' : ''}
            </button>
            <button onClick={() => open('export')} disabled={!report.Rows}>
              <Download />
              Export
            </button>
          </div>
          <Chart page={page} filter={filter} update={update} />
          <div className={'workspace ' + (selected ? 'split' : '')}>
            <Events
              page={page}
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
              <Inspector event={selected} toggle={toggle} close={() => show(false)} error={notify} />
            )}
          </div>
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
                  if (dialog === 'collection') void api.Cancel()
                  close()
                }
          }
        >
          {dialog === 'busy' && <Busy progress={progress} />}
          {dialog === 'replace' && (
            <>
              <p>
                Opening {replacement === 'sample' ? 'sample data' : 'new files'} clears the current timeline
                and its bookmarks. Save any work you want to keep first.
              </p>
              <footer>
                <button onClick={close}>Cancel</button>
                <button className="primary" onClick={() => replace(replacement)}>
                  Continue
                </button>
              </footer>
            </>
          )}
          {dialog === 'collection' && report && (
            <Collection
              connected={connected}
              setConnected={connection}
              error={error}
              report={report}
              close={close}
              start={(scope) => load('Collecting events', () => api.Collect(scope))}
            />
          )}
          {dialog === 'coverage' && report && <Coverage report={report} save={() => save('json', true)} />}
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
            <Help
              connected={connected}
              disconnect={async () => {
                await api.Disconnect()
                connection('')
              }}
              sample={() => confirm('sample')}
            />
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
