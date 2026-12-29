import { RecordText } from '@afakt/ui'
import React, { useRef, useLayoutEffect } from 'react'
import { type AlarmLevel } from '@afakt/ui'
import { DemoShell } from './DemoShell'
import { RecordView, type Evidence } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { issue } from './sb-c08-patterns'
import { at } from './sb-c08-patterns'
import { Time } from '@afakt/ui'
import './InteractionPatterns.css'

export function Screen({
  title,
  children,
  scope = 'Pull requests',
  ...shell
}: {
  title: string
  children: React.ReactNode
  scope?: string
  /** Without this prop, the example has no alarms. Pass `undefined` for an example that can't know. */
  counts?: Record<AlarmLevel, number>
}) {
  return (
    <DemoShell
      counts={{ now: 0, today: 0 }}
      {...shell}
      defaultCollapsed
      defaultCurrent={scope}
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
    </DemoShell>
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
    <RecordView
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
