import { RecordText } from '../../../../_lib/record-text'
import React, { useEffect, useState } from 'react'
import { expect, within, userEvent } from 'storybook/test'
import { AppShell } from '../../../../platforms/web/app-shell'
import { Checkbox } from '../../../../components/checkbox'
import { Button } from '../../../../components/button'
import { StatusChip } from '../../../../components/status-chip'
import { Time } from '../../../../_lib/time'
import type { Flow } from '../../../../_lib/fixtures/sb-c17-journeys'
import '../../../../_lib/disabled.css'
import './journey.css'

const destinations: Record<string, string> = {
  Factory: 'Pull requests', Products: 'Catalog', Platform: 'Hosts', Planning: 'Issues',
  Knowledge: 'Reading a document', Insights: 'Flow measures', Intent: 'Conversation',
}

function RecordFields({ item }: { item: Flow[string] }) {
  const layer = item.record.split(' / ')[0]
  const layout = item.title === 'Cycle board' ? 'board'
    : layer === 'Intent' ? 'thread' : layer === 'Knowledge' ? 'reader' : 'properties'
  return <dl className={layout}>
    {Object.entries(item.fields).map(([label, value]) => {
      const percent = layer === 'Insights' && typeof value === 'string' && value.match(/^(\d+)%/)
      return <div key={label}>
        <dt className="tbhbdev-label"><RecordText>{label}</RecordText></dt>
        <dd>{typeof value === 'number' ? <b className="count" data-zero={!value}>{value}</b>
          : /^\d{4}-/.test(value) ? <Time iso={value} />
          : value.startsWith('sha256:') ? <code>{value}</code> : <RecordText>{value}</RecordText>}
          {percent && <div className="measure"><i style={{ width: percent[1] + '%' }} /></div>}
        </dd>
      </div>
    })}
  </dl>
}

export function Journey({ flow, start }: { flow: Flow; start: string }) {
  const shared = new Set(Object.values(flow).map(item => item.record.split(' / ')[0])).size > 1
  const storageKey = 'tbhbdev.journey.' + location.search
  const remember = shared && !location.search.includes('--play')
  const [saved] = useState(() => {
    const navigation = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming
    if (remember && navigation?.type === 'reload') {
      return JSON.parse(sessionStorage.getItem(storageKey) ?? 'null')
    }
  })
  const [path, setPath] = useState<string[]>(saved?.path ?? [start])
  const [restricted, setRestricted] = useState<boolean>(saved?.restricted ?? false)
  const [denied, setDenied] = useState(false)
  useEffect(() => {
    if (remember) sessionStorage.setItem(storageKey, JSON.stringify({ path, restricted }))
  }, [remember, storageKey, path, restricted])
  function navigate(next: string[]) {
    setPath(next)
    setRestricted(false)
    setDenied(false)
  }
  const current = path.at(-1)!
  const item = flow[current]
  const layer = item.record.split(' / ')[0]
  const alarm = item.record.includes('Alarm') || 'Alarm 36' in item.fields
  const destination = alarm && layer === 'Factory' ? 'Active alarms' : destinations[layer] ?? 'Catalog'
  const actions = Object.entries(item.actions)
  return <AppShell key={destination} defaultCurrent={destination} defaultCollapsed={['Knowledge', 'Insights', 'Intent'].includes(layer) || !destinations[layer]} showHeading={false}
    counts={alarm ? { 'Active alarms': ['History', 'Quiet', 'Regression', 'Recognized', 'Unrecognized'].includes(current) ? 0 : 1 } : undefined}>
    <article className="journey" data-testid={current} aria-live="polite">
      <code>{item.record}</code>
      <div className="journey-title">
        <h1><RecordText>{item.title}</RecordText></h1>
        <StatusChip state={item.state}><RecordText>{item.status}</RecordText></StatusChip>
      </div>
      <div className="journey-grid">
        <section>
          <RecordFields item={item} />
          <footer>
            {actions.map(([label, next], index) =>
              <Button key={label} primary={!index} onClick={() => navigate([...path, next])}><RecordText>{label}</RecordText></Button>)}
            {item.blocked && <Button disabled>{item.blocked}</Button>}
            {path.length > 1 && <Button onClick={() => restricted ? setDenied(true) : navigate(path.slice(0, -1))}>Back</Button>}
            {!actions.length && <Button onClick={() => navigate([Object.keys(flow)[0]])}>Start over</Button>}
          </footer>
          {denied && <p role="alert">Access to the previous record changed. This record remains open.</p>}
        </section>
        <aside>
          <h2 className="tbhbdev-label">Record trail</h2>
          {path.slice(restricted ? -1 : -4).map((key, index) => <div key={index}>
            <code>{flow[key].record}</code>
            <strong><RecordText>{flow[key].title}</RecordText></strong>
            <span>{flow[key].actor} · <RecordText>{flow[key].status}</RecordText></span>
          </div>)}
          {shared && path.length > 1 && <Checkbox checked={restricted} onCheckedChange={value => {
            setRestricted(value === true)
            setDenied(false)
          }}>Simulate loss of access to previous record</Checkbox>}
        </aside>
      </div>
    </article>
  </AppShell>
}

export function walk(flow: Flow) {
  return async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const canvas = within(canvasElement)
    async function visit(key: string, returnToParent = false) {
      const item = flow[key]
      const screen = within(await canvas.findByTestId(key))
      await expect(screen.getByRole('heading', { name: item.title })).toBeVisible()
      await expect(screen.getAllByText(item.record)[0]).toBeVisible()
      const trail = screen.getAllByText((_, element) =>
        element?.tagName === 'SPAN' && element.textContent === item.actor + ' · ' + item.status)
      await expect(trail.at(-1)!).toBeVisible()
      if (item.blocked) await expect(screen.getByRole('button', { name: item.blocked })).toBeDisabled()
      for (const [label, next] of Object.entries(item.actions).reverse()) {
        await userEvent.click(canvas.getByRole('button', { name: label }))
        const back = returnToParent || label !== Object.keys(item.actions)[0]
        await visit(next, back)
        if (back) {
          await userEvent.click(canvas.getByRole('button', { name: 'Back', exact: true }))
          await canvas.findByTestId(key)
        }
      }
    }
    await visit(Object.keys(flow)[0])
  }
}
