import React, { useEffect, useRef, useState } from 'react'
import { AppShell } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { RecordSurfacesValue as Value, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import { examples } from './sb-c07-views'
import './record-example.css'

type ExampleProps = {
  object: keyof typeof examples
  variant: string
  View: React.ComponentType<ViewProps>
  Detail: React.ComponentType<ViewProps>
  panel?: boolean
  cited?: boolean
}

export function RecordExample({ object, variant, View, Detail, panel, cited }: ExampleProps) {
  const record = examples[object][variant]
  const sheet = useRef<HTMLDialogElement>(null)
  const origin = useRef<HTMLAnchorElement>(null)
  const turn = useRef<HTMLButtonElement>(null)
  const back = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(true)
  const href = '#'+record.id+(cited ? '-'+record.revision : '')

  useEffect(() => {
    setBusy(false)
    const restore = () => {
      if (!location.hash || location.hash === href) setOpen(location.hash === href)
    }
    window.addEventListener('hashchange', restore)
    return () => window.removeEventListener('hashchange', restore)
  }, [href])

  useEffect(() => {
    if (open) back.current?.focus()
    else origin.current?.focus()
  }, [open])

  function follow(event: React.MouseEvent<HTMLAnchorElement>) {
    if (event.metaKey || event.ctrlKey || event.shiftKey) return
    origin.current = event.currentTarget
    if (panel && matchMedia('(max-width: 46rem)').matches) {
      event.preventDefault()
      sheet.current?.showModal()
    }
  }
  const [action, setAction] = useState('')
  function inspect() {
    setAction(document.activeElement?.textContent ?? '')
    sheet.current?.showModal()
  }
  const props = { record, href, selected: variant === 'Selected', onOpen: follow }
  return <AppShell showHeading={false} defaultCollapsed counts={record.alarm ? {
    'Active alarms': 1, Shelved: 0, 'Suppressed by design': 0, 'Out of service': 0, Disabled: 0,
  } : undefined}>
    <div className="rs-example" aria-busy={busy}>
      {panel && <div className="rs-turn">
        <p>Person · Ada Park</p>
        <Button ref={turn} onClick={inspect}>Review <code>{record.id}</code> in context</Button>
      </div>}
      <div hidden={open}><View {...props} onAction={inspect} /></div>
      {open && <>
        <Button ref={back} onClick={() => history.back()}>Back</Button>
        <Detail {...props} />
      </>}
      <dialog ref={sheet} aria-label={panel ? record.title : action} onClose={() => turn.current?.focus()}>
        <form method="dialog"><Button>Close</Button></form>
        {panel ? <Detail {...props} /> : <>
          <h2>{action}</h2>
          <p>{record.title}</p>
          <p>{record.evidence}</p>
          <p>{record.history}</p>
          {Object.entries(record.fields).map(([key, value]) => <p key={key}>{key} · <Value value={value} /></p>)}
        </>}
      </dialog>
      <div role="status">{open && (cited ? 'Saved revision' : 'Record opened')}</div>
    </div>
  </AppShell>
}
