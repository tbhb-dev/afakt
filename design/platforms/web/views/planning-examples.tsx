import React, { useEffect, useRef, useState } from 'react'
import './planning-examples.css'
import { AppShell } from '../app-shell'
import { Button } from '../../../components/button'
import { scenarios, type ObjectKey } from '../../../_lib/fixtures/sb-c05-views'
import type { RecordData } from './record-surfaces'

type Surface = React.ComponentType<{ record: RecordData }>

export function PlanningExamples({ object, view, View, Detail }: {
  object: ObjectKey
  view: string
  View: Surface
  Detail: Surface
}) {
  const [fresh, setFresh] = useState(false)
  const [opened, setOpened] = useState<RecordData>()
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const close = () => dialog.current?.close()
    window.addEventListener('popstate', close)
    return () => window.removeEventListener('popstate', close)
  }, [])
  const rows = scenarios(object, view)
  const current = ['person', 'policy', 'park-record'].includes(object) ? 'Hosts' :
    ['issue', 'plan', 'milestone'].includes(object) ? 'Issues' : 'Catalog'
  return <AppShell defaultCurrent={current} defaultCollapsed showHeading={false}>
    <div className="rv-gallery planning-examples">
      {rows.map(([name, example]) => {
        const stale = example.mark === 'Unknown'
        const data = stale && fresh ? rows[0][1] : example
        const href = '#' + data.id + (view === 'citation' ? '/' + data.revision : '')
        return <section key={name}>
          <h3 className="rv-label tbhbdev-label">{stale && fresh ? 'Refreshed' : name}</h3>
          <View record={{
            ...data, href,
            onRetry: stale ? () => setFresh(true) : undefined,
            onOpen(event) {
              event.preventDefault()
              history.pushState(null, '', href)
              setOpened(data)
              dialog.current?.showModal()
            },
          }} />
        </section>
      })}
      <div role="status">{fresh && 'Evidence refreshed'}</div>
      <dialog ref={dialog} aria-label="Record inspection" onCancel={event => {
        event.preventDefault()
        history.back()
      }}>
        {opened && <Detail record={opened} />}
        <Button onClick={() => history.back()}>Back</Button>
      </dialog>
    </div>
  </AppShell>
}
