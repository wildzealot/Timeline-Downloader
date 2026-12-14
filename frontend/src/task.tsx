import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import type { ScheduledTask, TaskAction } from './api'
import './task.css'

type Field = [string, string]

function actionFields(a: TaskAction): Field[] {
  if (a.Kind === 'ComHandler') {
    return [
      ['COM class ID', a.ClassID || 'Not recorded'],
      ['Handler data', a.Data],
    ]
  }
  if (a.Kind !== 'Exec') return [['Action type', a.Kind]]
  return [
    ['Executable', a.Command || (a.CommandLine || a.Script ? '' : 'Not recorded')],
    ['Command line', a.CommandLine],
    ['Script', a.Script],
    ['Arguments', a.Arguments],
    ['Working directory', a.Directory],
  ]
}

function TaskFields({ fields }: { fields: Field[] }) {
  return (
    <dl>
      {fields.map(([label, value]) =>
        value ? (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ) : null,
      )}
    </dl>
  )
}

export function TaskPanel({ task, error }: { task: ScheduledTask; error: (s: string) => void }) {
  const [copied, setCopied] = useState(false)
  const name = task.Name || 'Not recorded'
  const identity: Field[] = [
    ['Task path', task.Path !== task.Name ? task.Path : ''],
    ['Task URI', task.URI !== task.Name && task.URI !== task.Path ? task.URI : ''],
    ['Run as', task.RunAs],
    ['Description', task.Description],
  ]
  const actions = task.Actions.map((action, i) => ({
    title: task.Actions.length > 1 ? 'Action ' + (i + 1) + ' of ' + task.Actions.length : 'Configured action',
    fields: actionFields(action),
    other: action.Kind !== 'Exec' && action.Kind !== 'ComHandler',
  }))
  const missing = actions.length === 0 && !task.Warning
  const copyDetails = async () => {
    // Copy labeled evidence as text. Never assemble or launch a command.
    const lines = (fields: Field[]) => fields.filter(([, value]) => value).map(([k, v]) => k + '\t' + v)
    const text = [
      'Task name\t' + name,
      ...lines(identity),
      ...actions.flatMap(({ title, fields }) => [title, ...lines(fields)]),
      missing ? 'Configured action\tNot recorded' : '',
      task.Warning,
      task.Source ? 'Source field\t' + task.Source : '',
    ]
    try {
      await navigator.clipboard.writeText(text.filter(Boolean).join('\n'))
      setCopied(true)
    } catch {
      error('Select the task details and press Ctrl+C to copy them.')
    }
  }
  return (
    <section className="task-panel" aria-label="Scheduled task details">
      <div className="task-heading">
        <h4>Task name</h4>
        <button className="link" onClick={copyDetails} aria-label="Copy task details">
          {copied ? <Check /> : <Copy />}
          <span role="status">{copied ? 'Copied' : 'Copy details'}</span>
        </button>
      </div>
      <div className="task-title">{name}</div>
      {missing && (
        <div className="task-action">
          <h4>Configured action</h4>
          <p>No action was recorded. The initiating process below identifies what triggered this event.</p>
        </div>
      )}
      {actions.map(({ title, fields, other }, i) => (
        <div key={i} className="task-action">
          <h4>{title}</h4>
          <TaskFields fields={fields} />
          {other && <p>See Raw JSON for this action’s parameters.</p>}
        </div>
      ))}
      {task.Warning && <p role="status">{task.Warning}</p>}
      <TaskFields fields={identity} />
      {task.Source && <small>Source field · {task.Source}</small>}
    </section>
  )
}
