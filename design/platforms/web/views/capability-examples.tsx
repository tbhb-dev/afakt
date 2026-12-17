import React, { useEffect, useRef, useState } from 'react'
import { AppShell } from '../app-shell'
import { Button } from '../../../components/button'
import { examples, updated, next } from '../../../_lib/fixtures/sb-c04-views'
import type { RecordData } from './record-surfaces'

type ExampleProps = {
  object: keyof typeof examples
  view: string
  states: string[]
  View: React.ComponentType<{ record: RecordData }>
  Detail: React.ComponentType<{ record: RecordData }>
}

export function Examples({ object, view, states, View, Detail }: ExampleProps) {
  const data = examples[object]
  const [fresh, setFresh] = useState(false)
  const [opened, setOpened] = useState<RecordData>()
  const dialog = useRef<HTMLDialogElement>(null)
  const citation = view === 'citation'
  const current = ({ host: 'Hosts', flag: 'Hosts', feedback: 'Catalog', incident: 'Active alarms',
    feature: 'Pull requests', improvement: 'Pull requests' } as Record<string,string>)[object] ?? 'Issues'
  useEffect(() => {
    function back() { dialog.current?.close() }
    window.addEventListener('popstate', back)
    return () => window.removeEventListener('popstate', back)
  }, [])
  const cases = ['Typical', 'Long text', citation ? 'Missing revision' : 'Missing fields',
    ...('alarm' in data ? ['Service alarm'] : []), 'Outcome']
  if (view === 'list-row') cases.splice(1, 0, 'Selected')
  if (!citation) cases.push('Stale evidence')
  return <AppShell defaultCurrent={current} showHeading={false} defaultCollapsed>
    <div className="rv-gallery">
      {cases.map(name => {
        const missing = name === 'Missing fields'
        const long = name === 'Long text'
        const ended = name === 'Outcome'
        const stale = name === 'Stale evidence' && !fresh
        const alarm = name === 'Service alarm'
        const id = data.id + (long ? '-archive-recovery-production-eastern-region' : alarm ? '-B' : '')
        const revision = name === 'Missing revision' ? undefined : ended ? 'r9' : 'r4'
        const record: RecordData = {
          ...data, id, revision, updated,
          title: long ? data.long : data.title,
          fields: missing ? [null, null, null, null] : [...data.fields],
          state: stale ? 'Unknown' : ended ? states[1] : alarm && object === 'host' ? 'Leased' : states[0],
          mark: stale ? 'Unknown' : ended ? 'Ended' : 'Routine',
          next: ended || stale ? undefined : next,
          result: ended ? data.result : undefined,
          alarm: alarm && 'alarm' in data ? data.alarm : undefined,
          selected: name === 'Selected',
          allowed: !missing && !citation,
          href: '#' + id + (citation ? '/' + revision : ''),
          onRetry: name === 'Stale evidence' ? () => setFresh(true) : undefined,
          onOpen(e) {
            e.preventDefault()
            history.pushState(null, '', record.href)
            setOpened({ ...record, onRetry: undefined })
            dialog.current?.showModal()
          },
        }
        if (object === 'host' && ended) {
          record.fields[0] = { Free: 0, Requested: 0 }
          record.evidence = 'The host no longer accepts requests.'
        }
        if (object === 'host' && alarm) {
          record.fields[0] = { Free: 0, Requested: 2 }
          record.relation = 'Current leases · Archive restore and manifest verification'
          record.evidence = 'No slots available. Transfer both leases before draining.'
        }
        if (object === 'incident' && ended) {
          record.fields[0] = 'Downloads restored.'
          record.fields[2] = 'Review the failover drill'
        }
        if (object === 'glossary-term' && ended) record.fields[3] = revision!
        return <section key={name}>
          <h3 className="rv-label tbhbdev-label">{name === 'Stale evidence' && fresh ? 'Refreshed' : name}</h3>
          <View record={record} />
        </section>
      })}
      <div role="status">{fresh && 'Evidence refreshed'}</div>
      <dialog ref={dialog} aria-label="Record inspection" onCancel={e => { e.preventDefault(); history.back() }}>
        {opened && <Detail record={opened} />}
        <Button onClick={() => history.back()}>Back</Button>
      </dialog>
    </div>
  </AppShell>
}
