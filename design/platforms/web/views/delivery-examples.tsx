import React, { useEffect, useRef, useState } from 'react'
import './delivery-examples.css'
import { AppShell } from '../app-shell'
import { Button } from '../../../components/button'
import { scenarios } from '../../../_lib/fixtures/sb-c06-views'
import type { RecordData } from './record-surfaces'

type Surface = React.ComponentType<{ record: RecordData }>

export function DeliveryExamples({ object, view, View, Detail }: {
  object: string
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
  const current = object === 'role' ? 'Hosts' : object === 'roadmap' ? 'Issues' :
    ['product', 'repository'].includes(object) ? 'Catalog' : 'Pull requests'
  return <AppShell defaultCurrent={current} defaultCollapsed showHeading={false}>
    <div className="rv-gallery delivery-examples">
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
              setOpened({ ...data, allowed: false })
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
