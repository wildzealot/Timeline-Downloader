export const categories = ['Process', 'Network', 'File', 'Sign-in', 'Registry', 'Other'] as const
export type Kind = (typeof categories)[number]
export type Entry = {
  ID: number
  Time: string
  Kind: Kind
  Activity: string
  Device: string
  Detail: string
  Account: string
  Source: string
  Bookmarked: boolean
}
export type Report = {
  Mode: string
  Scope: string
  Unmatched: string[] | null
  Start: number
  End: number
  Rows: number
  Skipped: number
  Undated: number
  Issues: number
  Sources: {
    Name: string
    From: string
    To: string
    Issue: string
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
  From: 0,
  To: 0,
  Ascending: false,
  Page: 1,
  Size: 8,
}
export type Page = {
  Start: number
  End: number
  Step: number
  Total: number
  Number: number
  Pages: number
  Bins: Partial<Record<Kind, number>>[]
  Events: Entry[]
}
export type Scope = { From: number; To: number; Devices: string[]; Accounts: string[] }
export type Plan = { Tables: string[]; Windows: number }
interface Desktop {
  Sample(): Promise<Report>
  Connect(tenant: string, client: string): Promise<string>
  Disconnect(): Promise<void>
  Plan(scope: Scope): Promise<Plan>
  Collect(scope: Scope): Promise<Report>
  ImportFiles(): Promise<Report>
  Query(filter: Filter): Promise<Page>
  Raw(id: number): Promise<string>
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
export const time = (n: number) => new Date(n).toISOString().slice(11, 16)
export const date = (n: number) =>
  new Date(n).toLocaleDateString('en-US', {
    timeZone: 'UTC',
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  })
export function range(start: number, end: number) {
  if (!end) return 'No dated events'
  const endDay = date(end - 1)
  return date(start) === endDay
    ? date(start) + '   ·   ' + time(start) + ' – ' + time(end - 1) + ' UTC'
    : date(start) + ' ' + time(start) + ' – ' + endDay + ' ' + time(end - 1) + ' UTC'
}
export function inputDate(v: string) {
  return v ? Date.parse(v + 'Z') : 0
}
export const message = (error: unknown) => (error instanceof Error ? error.message : String(error))
