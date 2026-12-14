import { useState } from 'react'
import { Check, ChevronRight, Copy, Maximize2, Search } from 'lucide-react'
import { displayTime, zone, type Entry, type Inspection, type SourceField } from './api'
import { Modal } from './dialogs'
import './evidence.css'

type Row = [string, string]
type ReportError = (message: string) => void

function Facts({ title, rows }: { title?: string; rows: Row[] }) {
  const present = rows.filter(([, value]) => value !== '')
  if (!present.length) return null
  return (
    <>
      {title && <h4>{title}</h4>}
      <dl>
        {present.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </>
  )
}

function TextEvidence({
  label,
  text,
  source,
  error,
}: {
  label: string
  text: string
  source?: string
  error: ReportError
}) {
  const [copied, setCopied] = useState(false)
  const [expanded, setExpanded] = useState(false)
  if (!text) return null
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
    } catch {
      error('Select the text and press Ctrl+C to copy it.')
    }
  }
  const copyButton = (
    <button className="link" aria-label={'Copy ' + label.toLowerCase()} onClick={copy}>
      {copied ? <Check /> : <Copy />}
      <span role="status">{copied ? 'Copied' : 'Copy'}</span>
    </button>
  )
  return (
    <section className="text-evidence" aria-label={label}>
      <div>
        <strong title={source}>{label}</strong>
        {copyButton}
        <button
          className="link"
          title="Expand text"
          aria-label={'Expand ' + label.toLowerCase()}
          onClick={() => setExpanded(true)}
        >
          <Maximize2 />
        </button>
      </div>
      <pre tabIndex={0}>{text}</pre>
      {expanded && (
        <Modal title={label} close={() => setExpanded(false)} problem="">
          <div className="reader-tools">
            <span>{source}</span>
            {copyButton}
          </div>
          <pre tabIndex={0}>{text}</pre>
        </Modal>
      )}
    </section>
  )
}

function processLabel(name: string, pid: string) {
  if (!pid) return name
  return name ? name + ' (PID ' + pid + ')' : 'PID ' + pid
}

type OverviewProps = {
  entry: Entry
  evidence: Inspection
  error: ReportError
  onRelated?: () => void
  opening: boolean
}

export function EvidenceOverview({ entry: e, evidence, error, onRelated, opening }: OverviewProps) {
  const fields = new Map<string, SourceField>()
  for (const field of evidence.Fields) {
    if (field.Key && field.Value !== '' && !fields.has(field.Key)) fields.set(field.Key, field)
  }
  const find = (...keys: string[]) => {
    for (const key of keys) {
      const match = fields.get(key)
      if (match) return match
    }
  }
  const f = (...keys: string[]) => find(...keys)?.Value ?? ''
  const snippet = (label: string, ...keys: string[]) => {
    const field = find(...keys)
    return field && <TextEvidence label={label} text={field.Value} source={field.Name} error={error} />
  }
  const wrapper = f('actiontype').toLowerCase() === 'onecyber'
  const subtype = wrapper ? f('cyberactiontypetypename') : ''
  const activity = (subtype || f('actiontype') || e.Activity).toLowerCase().replace(/[\s._-]/g, '')
  const created = activity === 'processcreated' || e.Activity === 'Process created'
  const audit = created && f('eventid') === '4688' && !!f('newprocessname')
  const image = audit
    ? f('newprocessname')
    : f('filename', 'processfilename', 'processname', 'image', 'targetfilename')
  const pid = audit ? f('newprocessid') : f('processid', 'newprocessid')
  const initiating = processLabel(
    f('initiatingprocessfilename', 'initiatingprocessname'),
    f('initiatingprocessid'),
  )
  const parent = processLabel(
    f('parentprocessname', 'parentprocessfilename', 'parentimage', 'creatorprocessname'),
    f('parentprocessid', 'parentid', 'creatorprocessid') || (audit ? f('processid') : ''),
  )
  const ancestor = processLabel(f('initiatingprocessparentfilename'), f('initiatingprocessparentid'))
  const block = find('scriptblocktext', 'scriptblock', 'powershellscriptblocktext', 'powershellscriptblock')
  const script = find('scriptcontent', 'scripttext', 'amsiscriptcontent')
  const ps =
    activity.includes('powershell') ||
    !!f('powershellcommand', 'powershellcommandline', 'powershellscriptblocktext', 'powershellscriptblock') ||
    (created && /(^|[\\/])(powershell|powershell_ise|pwsh)(\.exe)?$/i.test(image)) ||
    (/^410[34]$/.test(f('eventid')) &&
      ((!!block && !f('providername', 'provider', 'channel')) ||
        /powershell/i.test(f('providername', 'provider', 'channel'))))
  const scriptEvent = ps || !!block || !!script || activity.includes('script')
  const assembly = evidence.Assembly
  const contributors = assembly?.Records?.length
    ? 'Source records ' + assembly.Records.map((id) => '#' + id).join(', ')
    : ''
  const part = f('messagenumber'),
    total = f('messagetotal')
  const commandLine = f('processcommandline', 'commandline')
  return (
    <div className="evidence">
      {wrapper && (
        <Facts
          rows={[
            ['Source event', f('actiontype')],
            ['Recorded subtype', subtype || 'Not recorded'],
            ['Description', f('description')],
          ]}
        />
      )}
      {created && (
        <Facts
          rows={[
            ['Process', processLabel(image, pid) || 'Not recorded'],
            ['Parent process', initiating || parent || 'Not recorded'],
            ['Grandparent', ancestor],
          ]}
        />
      )}
      {onRelated && (
        <button className="link follow-process" disabled={opening} onClick={onRelated}>
          {created ? 'View parent event' : 'View initiating event'} #{evidence.RelatedID} <ChevronRight />
        </button>
      )}
      {scriptEvent && (
        <>
          {snippet(
            ps ? 'PowerShell command' : 'Script command',
            'powershellcommand',
            'command',
            'commandinvocation',
          )}
          {snippet('PowerShell command line', 'powershellcommandline')}
          {assembly?.Notice && (
            <p className="evidence-warning" role="status">
              {assembly.Notice}
            </p>
          )}
          {assembly?.Text && (
            <>
              <TextEvidence
                label={'Assembled script block · ' + assembly.Records?.length + ' parts'}
                text={assembly.Text}
                source={contributors}
                error={error}
              />
              <p className="evidence-note">{contributors}</p>
            </>
          )}
          {!assembly?.Text && block && (
            <TextEvidence
              label={assembly ? 'Recorded fragment' : 'Script block'}
              text={block.Value}
              source={block.Name}
              error={error}
            />
          )}
          {script && (!assembly || block) && (
            <TextEvidence label="Script content" text={script.Value} source={script.Name} error={error} />
          )}
          {assembly && !assembly.Text && !block && script && (
            <TextEvidence label="Recorded fragment" text={script.Value} source={script.Name} error={error} />
          )}
          {ps && snippet('Module payload', 'payload')}
          <Facts
            rows={[
              ['Script path', f('scriptpath', 'scriptname', 'path')],
              ['Script block ID', f('scriptblockid')],
              ['This record', part && total ? 'Part ' + part + ' of ' + total : ''],
              ['Host application', f('hostapplication')],
              ['Runspace ID', f('runspaceid')],
            ]}
          />
        </>
      )}
      {!scriptEvent && !evidence.Task && snippet('Command', 'command')}
      {snippet(
        evidence.Task ? 'Event process command line' : 'Command line',
        'processcommandline',
        'commandline',
      )}
      {created && !commandLine && <p className="evidence-note">No process command line was recorded.</p>}
      {created &&
        snippet(
          'Parent command line',
          'initiatingprocesscommandline',
          'parentprocesscommandline',
          'parentcommandline',
        )}
      {ps && !block && !script && <p className="evidence-note">This event contains no script block text.</p>}
      {!created && (
        <Facts
          title="File"
          rows={[
            ['File name', image],
            ['Folder path', f('folderpath', 'filepath', 'targetfilepath')],
            ['Previous name', f('previousfilename', 'oldfilename')],
            ['Previous path', f('previousfolderpath', 'oldfilepath')],
            ['Size in bytes', f('filesize')],
            ['Origin URL', f('fileoriginurl')],
            ['Referrer URL', f('fileoriginreferrerurl')],
            ['Origin IP', f('fileoriginip')],
          ]}
        />
      )}
      <Facts
        title="Registry"
        rows={[
          ['Registry key', f('registrykey')],
          ['Value name', f('registryvaluename')],
          ['Value type', f('registryvaluetype')],
          ['Previous key', f('previousregistrykey')],
          ['Previous name', f('previousregistryvaluename')],
          ['Previous data', f('previousregistryvaluedata')],
          ['Value data', f('registryvaluedata')],
        ]}
      />
      <Facts
        title={e.Kind === 'Sign-in' ? 'Sign-in' : 'Identity'}
        rows={[
          ['Account', e.Kind === 'Sign-in' ? e.Account : ''],
          ['Domain', f('accountdomain')],
          ['Target account', f('targetaccountupn', 'targetaccountname')],
          ['SID', f('accountsid')],
          ['Logon type', f('logontype')],
          ['Logon ID', f('logonid')],
          ['Local admin', f('islocaladmin')],
          ['Application', f('application', 'appdisplayname')],
          ['Authentication', f('authenticationprotocol', 'authenticationrequirement')],
          ['Failure reason', f('failurereason', 'errormessage')],
          ['Error code', f('errorcode')],
        ]}
      />
      <Facts
        title="Network"
        rows={[
          ['Remote URL', f('remoteurl', 'url', 'domainname')],
          ['Remote device', f('remotedevicename')],
          ['Remote IP', f('remoteip', 'destinationipaddress', 'destinationip')],
          ['Remote port', f('remoteport', 'destinationport')],
          ['Local IP', f('localip', 'sourceipaddress', 'sourceip')],
          ['Local port', f('localport', 'sourceport')],
          ['IP address', f('ipaddress')],
          ['Protocol', f('protocol')],
        ]}
      />
      {e.AlertID && (
        <Facts
          title="Alert"
          rows={[
            ['Alert ID', e.AlertID],
            ['Incident ID', f('incidentid')],
            ['Severity', f('severity')],
            ['Status', f('status')],
            ['Evidence role', f('evidencerole')],
            ['Entity type', f('entitytype')],
            ['Techniques', f('attacktechniques')],
          ]}
        />
      )}
      {created && (
        <Facts
          title="Process details"
          rows={[
            ['Folder path', f('folderpath', 'filepath')],
            ['Started', f('processcreationtime')],
            ['Unique ID', f('processuniqueid', 'processguid')],
            ['Integrity', f('processintegritylevel')],
            ['Elevation', f('processtokenelevation')],
            ['Original name', f('processversioninfooriginalfilename')],
            ['Company', f('processversioninfocompanyname')],
          ]}
        />
      )}
      {!created && (
        <>
          <Facts
            title="Process context"
            rows={[
              ['Initiating process', initiating],
              ['Parent of initiator', ancestor],
              ['Parent process', parent],
              ['Process ID', f('processid')],
            ]}
          />
          {snippet('Initiator command line', 'initiatingprocesscommandline')}
          {snippet('Parent command line', 'parentprocesscommandline', 'parentcommandline')}
        </>
      )}
      <Facts
        title={created ? 'Parent details' : 'Initiator details'}
        rows={[
          ['Path', f('initiatingprocessfolderpath')],
          ['Account', f('initiatingprocessaccountupn', 'initiatingprocessaccountname')],
          ['Started', f('initiatingprocesscreationtime')],
          [
            'Unique ID',
            f('initiatingprocessuniqueid') ||
              (created ? f('parentprocessuniqueid', 'parentprocessguid') : ''),
          ],
          ['Integrity', f('initiatingprocessintegritylevel')],
          ['Elevation', f('initiatingprocesstokenelevation')],
          ['Signature', f('initiatingprocesssignaturestatus')],
          ['SHA-256', f('initiatingprocesssha256')],
          ['SHA-1', f('initiatingprocesssha1')],
          ['MD5', f('initiatingprocessmd5')],
        ]}
      />
      <Facts
        title={created ? 'Process image hashes' : 'File hashes'}
        rows={[
          ['SHA-256', f('sha256', 'filesha256')],
          ['SHA-1', f('sha1', 'filesha1')],
          ['MD5', f('md5', 'filemd5')],
        ]}
      />
      <Facts
        title="Event context"
        rows={[
          ['Timestamp', e.Time ? displayTime(e.Time) + ' ' + zone() : 'Undated'],
          ['Device', e.Device],
          ['Device ID', f('deviceid')],
          ['Account', e.Account],
          [
            'Details',
            !evidence.Task
              ? f(
                  'details',
                  'description',
                  'activitydetails',
                  'eventdescription',
                  'actiondescription',
                  'eventdetails',
                  'objectname',
                )
              : '',
          ],
          ['Provider', f('providername', 'provider')],
          ['Event ID', f('eventid')],
          ['Report ID', f('reportid')],
          ['Source', e.Source],
          ['Record', '#' + e.ID + (e.Duplicate ? ' · Exact repeat' : '')],
          ['Record SHA-256', e.SHA256],
        ]}
      />
    </div>
  )
}

export function FieldBrowser({ fields }: { fields: SourceField[] }) {
  const [query, setQuery] = useState('')
  const [limit, setLimit] = useState(60)
  const term = query.trim().toLowerCase()
  const matches = term
    ? fields.filter(
        (field) => field.Name.toLowerCase().includes(term) || field.Value.toLowerCase().includes(term),
      )
    : fields
  return (
    <div className="field-browser">
      <label className="search">
        <Search />
        <input
          type="search"
          aria-label="Find a field"
          placeholder="Find a field or value"
          value={query}
          onChange={(ev) => {
            setQuery(ev.target.value)
            setLimit(60)
          }}
        />
      </label>
      <p className="evidence-note" role="status">
        {matches.length ? matches.length + ' of ' + fields.length + ' fields' : 'No matching fields'}
      </p>
      <dl>
        {matches.slice(0, limit).map(({ Name, Value, Null }, i) => (
          <div key={i}>
            <dt>{Name}</dt>
            <dd>{Null ? <em>null</em> : Value === '' ? <em>Empty string</em> : Value}</dd>
          </div>
        ))}
      </dl>
      {matches.length > limit && <button onClick={() => setLimit(limit + 60)}>Show more fields</button>}
    </div>
  )
}
