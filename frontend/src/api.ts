export const categories = ['Process', 'Network', 'File', 'Sign-in', 'Registry', 'Other', 'Alert'] as const
export type Kind = (typeof categories)[number]
type CategoryCounts = Partial<Record<Kind, number>>
export type Entry = {
  ID: number
  Time: string
  Kind: Kind
  Activity: string
  Device: string
  Detail: string
  Context?: string
  Account: string
  Source: string
  Bookmarked: boolean
  Note: string
  SHA256: string
  Duplicate: boolean
  AlertID: string
  TaskName?: string
  TaskAction?: string
}
export type TaskAction = {
  Kind: string
  Command: string
  Arguments: string
  Directory: string
  Script: string
  CommandLine: string
  ClassID: string
  Data: string
}
export type ScheduledTask = {
  Name: string
  Path: string
  URI: string
  RunAs: string
  Description: string
  Actions: TaskAction[]
  Source: string
  Warning: string
}
export type SourceField = { Key: string; Name: string; Value: string; Null?: boolean }
export type Inspection = {
  Raw: string
  Task?: ScheduledTask
  Fields: SourceField[]
  RelatedID: number
  Assembly?: { Text: string; Notice: string; Records: number[] | null }
}
export type Report = {
  RecoveryID?: string
  CollectionPasses?: number
  GraphRecovery?: {
    Table: string
    Phase: string
    From: string
    To: string
    First: string
    Last: string
    RetryAfter: string
    State: string
    Limited: number
    Deferred: number
    Retries: number
    Saved: number
  }[]
  CategoryCounts: CategoryCounts | null
  Recheck?: Report['Comparison']
  Comparison?: {
    State?: string
    Automatic?: boolean
    Reason?: string
    From?: string
    To?: string
    Passes?: number
    Recovered?: number
    Checked: string
    Matched: number
    Empty: number
    Different: number
    Unavailable: number
    Intervals: {
      Checked?: string
      Recovered?: number
      Attempts?: number
      Table: string
      Provider: string
      From: string
      To: string
      Saved: number
      Service: number
      Issue: string
    }[]
  }
  Mode: string
  Paused: boolean
  Captured: string
  Warnings: string[] | null
  Duplicates: number
  Scope: string
  Unmatched: string[] | null
  Start: number
  End: number
  Rows: number
  Skipped: number
  Undated: number
  Issues: number
  Sources: {
    Supplement?: boolean
    Retryable?: boolean
    Name: string
    From: string
    To: string
    Issue: string
    First: string
    Last: string
    Provider: string
    SHA256: string
    Rows: number
    Skipped: number
    Undated: number
  }[]
}
export type Progress = { Name: string; Done: number; Total: number; Rows: number }
export type Filter = {
  Search: string
  Device: string
  Account: string
  Kind: string
  Marked: boolean
  Noted: boolean
  Unique: boolean
  ID: number
  From: number
  To: number
  Ascending: boolean
  Page: number
  Size: number
}
export const initial: Filter = {
  Search: '',
  Device: '',
  Account: '',
  Kind: '',
  Marked: false,
  Noted: false,
  Unique: false,
  ID: 0,
  From: 0,
  To: 0,
  Ascending: false,
  Page: 1,
  Size: 8,
}
export type Page = {
  CategoryCounts: CategoryCounts
  Start: number
  End: number
  Step: number
  Total: number
  Number: number
  Pages: number
  Bins: Partial<Record<Kind, number>>[]
  Events: Entry[]
}
export type Scope = {
  From: number
  To: number
  Devices: string[]
  Accounts: string[]
  Tables: string[]
  Alerts: boolean
  Details: boolean
  Extended: boolean
  Archive: string
  Workspace: string
  Lake: string
  Boundary: number
  ArchiveAfter: number
}
export type Plan = {
  CanQueue?: boolean
  Tables: string[]
  Windows: number
  Boundary: number
  Checks: {
    Provider: string
    Table: string
    First: string
    Last: string
    From: string
    To: string
    Rows: number
    Issue: string
  }[]
}
export type Book = {
  Name: string
  Findings: string
  Searches: Record<string, Filter>
  CanResume: boolean
  CaseMethod: 'windows' | 'browser' | ''
  LiveIssue: string
  Schedulable?: boolean
  Details: boolean
}
export type DailyStatus = {
  RetryAt: number
  DetailsAt: number
  PendingRows: number
  ID: string
  Name: string
  At: string
  State: string
  Message: string
  Through: number
  Last: number
  Added: number
  NewFindings: number
  TotalFindings: number
}
export type Local = { ID: string; Time: string; Bytes: number }
export type Alert = {
  ID: string
  Time: string
  Title: string
  Severity: string
  Status: string
  Description: string
  RecommendedActions: string
  IncidentID: string
  Incident: string
  IncidentStatus: string
  Issue: string
  Techniques: string[] | null
  Evidence: string[]
  Records: number[]
}
export type Entity = {
  Name: string
  Device: string
  Account: string
  Parent: string
  ProcessID: string
  ParentID: string
  ParentRecord: number
  Time: string
  Count: number
  ID: number
}
export type Analysis = {
  Entities: Entity[]
  Comparison: { Kind: string; Before: number; After: number }[]
  Bookmarks: number
  Notes: number
  Limited: boolean
}

export type OfflineReport = Record<
  'Import' | 'Investigation' | 'Case' | 'Export' | 'Cleanup',
  'passed' | 'failed' | 'skipped'
>
export type Environment = {
  Offline: OfflineReport
  Storage: boolean
  Managed: boolean
  StoreBuild: boolean
  StoreOrigin: boolean
  Connected: boolean
  Details: boolean
  Helper: boolean
  Signature: 'unsigned' | 'verified' | 'unknown'
}
export type Assessment = { plan: Plan; when: number; targets: number; end: number }
export function registration([tenant, client, policy]: string[]) {
  if (policy === 'managed' || policy === 'publisher') {
    return { tenant, client, managed: policy === 'managed', publisher: policy === 'publisher' }
  }
  return {
    tenant: localStorage.getItem('directory') || tenant,
    client: localStorage.getItem('application') || client,
    managed: false,
    publisher: false,
  }
}

interface Desktop {
  StreamStatus(): Promise<import('./recovery').StreamStatus>
  WatchStream(): Promise<void>
  StopStream(): Promise<void>
  Recoveries(): Promise<import('./recovery').Recovery[]>
  SyncRecovery(id: string): Promise<Report | null>
  RecoveryAction(id: string, action: string): Promise<void>
  Readiness(): Promise<Environment>
  CompareCounts(): Promise<Report>
  Sample(): Promise<Report>
  Connect(tenant: string, client: string, details: boolean, method: string): Promise<string>
  Registration(): Promise<string[]>
  OpenSetupPage(page: 'entra' | 'guide' | 'publisher'): Promise<void>
  ReviewOrganization(
    details: boolean,
  ): Promise<'returned' | 'declined' | 'incomplete' | 'timeout' | 'cancelled'>
  Notebook(): Promise<Book>
  Note(id: number, note: string): Promise<void>
  Assess(title: string, findings: string): Promise<void>
  Search(name: string, f: Filter, remove: boolean): Promise<void>
  Alerts(): Promise<Alert[]>
  Analyze(kind: string, q: string, cut: number): Promise<Analysis>
  Library(): Promise<Local[]>
  Schedules(): Promise<DailyStatus[]>
  Hunts(q: import('./hunts').HuntQuery): Promise<import('./hunts').HuntPage>
  ReviewFinding(id: string, state: string): Promise<void>
  SelectHunts(families: string[]): Promise<void>
  Indicators(input: string, action: string): Promise<import('./hunts').FeedResult>
  PreviewQuery(input: string, from: number, to: number): Promise<import('./hunts').ExpertRun>
  RunQuery(input: string, from: number, to: number, reviewed: string): Promise<import('./hunts').ExpertRun>
  StartDaily(name: string, at: string): Promise<DailyStatus>
  StopDaily(id: string): Promise<void>
  RemoveLocal(id: string): Promise<void>
  OpenCase(id: string): Promise<Report>
  Resume(extend: boolean): Promise<Report>
  Refresh(): Promise<Report>
  Document(kind: string): Promise<string>
  Portal(kind: string, id: string): Promise<void>
  Disconnect(): Promise<void>
  Plan(scope: Scope): Promise<Plan>
  Collect(scope: Scope, chooseDestination: boolean): Promise<Report>
  ImportFiles(): Promise<Report>
  ImportedDevices(): Promise<string[]>
  Query(filter: Filter): Promise<Page>
  Raw(id: number): Promise<string>
  Inspect(id: number): Promise<Inspection>
  Mark(id: number, on: boolean): Promise<void>
  Export(format: string, filter: Filter): Promise<string>
  Cancel(): Promise<void>
}
declare global {
  interface Window {
    go: { main: { App: Desktop } }
    runtime: {
      WindowMaximise?: () => void
      EventsOn: (event: string, cb: (value: Progress) => void) => () => void
    }
  }
}
export const api = window.go?.main?.App
export const num = (n: number) => n.toLocaleString('en-US')
export const eventsLabel = (n: number) => num(n) + (n === 1 ? ' event' : ' events')
export const localISO = (n: number) => new Date(n).toISOString().slice(0, 16)
export const utc = (s: string) => (s ? s.replace('T', ' ').replace(/Z$/, '') : 'Undated')
export function zone() {
  return localStorage.getItem('local') === 'true' ? 'Local' : 'UTC'
}
export function clockISO(n: number) {
  return new Date(n - (zone() === 'Local' ? new Date(n).getTimezoneOffset() * 60000 : 0)).toISOString()
}
export const displayTime = (s: string) =>
  s ? (zone() === 'UTC' ? utc(s) : utc(clockISO(Date.parse(s)))) : 'Undated'
export const time = (n: number) => clockISO(n).slice(11, 16)
export const date = (n: number) =>
  new Date(n).toLocaleDateString('en-US', {
    timeZone: zone() === 'UTC' ? 'UTC' : undefined,
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  })
export function range(start: number, end: number) {
  if (!end) return 'No dated events'
  const endDay = date(end - 1)
  return date(start) === endDay
    ? date(start) + '   ·   ' + time(start) + ' – ' + time(end - 1) + ' ' + zone()
    : date(start) + ' ' + time(start) + ' – ' + endDay + ' ' + time(end - 1) + ' ' + zone()
}
export function inputDate(v: string) {
  return v ? Date.parse(v + 'Z') : 0
}
export const message = (error: unknown) => (error instanceof Error ? error.message : String(error))
