import { RecordText } from '../_lib/record-text'
import React, { useRef, useLayoutEffect } from 'react'
import { AppShell } from '../platforms/web/app-shell'
import { ObjectView, type Evidence } from '../platforms/web/views/object-view'
import { Button } from '../components/button'
import { issue, at } from '../_lib/fixtures/sb-c08-patterns'
import { Time } from '../_lib/time'
import '../_lib/disabled.css'
import './interaction-patterns.css'

export function Screen({
  title,
  children,
  scope = 'Pull requests',
  counts,
}: {
  title: string
  children: React.ReactNode
  scope?: string
  counts?: Record<string, number>
}) {
  return (
    <AppShell
      defaultCollapsed
      defaultCurrent={scope}
      counts={counts}
      showHeading={false}
    >
      <div className="flow-demo">
        <div className="signal">
          ◇ Sky Route / {scope === 'Issues' ? 'Planning' : 'Factory'} / Flight
          controls
        </div>
        <h1><RecordText>{title}</RecordText></h1>
        {children}
      </div>
    </AppShell>
  )
}
export function Count({ label, n }: { label: string; n: number }) {
  return (
    <span className="figure">
      {label}
      <b className="record-id" data-active={!!n}>{n}</b>
    </span>
  )
}
export function Stamp({ m = 0, date = false }) {
  return <Time iso={at(m)} date={date} />
}
export function Work({
  record = issue,
  panel = false,
}: {
  record?: Evidence
  panel?: boolean
}) {
  return (
    <ObjectView
      layout={panel ? 'session-panel-entry' : 'card'}
      label={record.kind}
      fields={Object.keys(record.values)}
      className="linked-work"
      record={record}
    />
  )
}
export function Sheet({
  title,
  close,
  children,
  busy = false,
  cancel = 'Back',
}: {
  title: string
  close: () => void
  children: React.ReactNode
  busy?: boolean
  cancel?: string
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const id = React.useId()
  useLayoutEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onKeyDown={(e) => {
        if (e.key !== 'Tab') return
        const controls = Array.from(
          e.currentTarget.querySelectorAll<HTMLElement>(
            'button:enabled,a[href],input:enabled,select:enabled,summary,textarea:enabled',
          ),
        ).filter((el) => el.checkVisibility())
        const first = controls[0],
          last = controls.at(-1)
        if (e.shiftKey ? e.target === first : e.target === last) {
          e.preventDefault()
          ;(e.shiftKey ? last : first)?.focus()
        }
      }}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
    >
      <h2 id={id}><RecordText>{title}</RecordText></h2>
      <div className="row">
        <Button disabled={busy} onClick={close}>
          {cancel}
        </Button>
      </div>
      {children}
    </dialog>
  )
}
