import { RecordText } from '../../../../_lib/record-text'
import { LinkedButton, LinkedSheet, NativeComposer, SessionFrame } from '../../../intent/screens/native-controls'
import { correction, exchanges } from '../../../../_lib/fixtures/sb-c54-session-left-side-is-a-chat'
import { Composer, ContactCard, Message, showLatest } from '../../../../patterns/conversation'
import React, { useState } from 'react'
import { AppShell } from '../../../../platforms/web/app-shell'
import { Button } from '../../../../components/button'
import { AlarmBadge } from '../../../../components/alarm-badge'
import { SidePanel } from '../../../../components/side-panel'
import { StatusChip } from '../../../../components/status-chip'
import { Sheet, Count, Stamp } from '../../../../patterns/interaction-patterns'
import { digest, events, flows, groups, type Flow } from '../../../../_lib/fixtures/sb-c53-idea-to-live-on-one-session-screen'
import '../../../../_lib/disabled.css'

export function Journey({ flow, start, native }: { native?: 'mac' | 'phone' | 'tablet'; flow: Flow; start: string }) {
  const steps: Record<string, readonly string[]> = flows[flow]
  const first = Object.keys(steps)[0]
  const [path, setPath] = useState(() => {
    const history = [first]
    while (history.at(-1) !== start && history.length < Object.keys(steps).length) {
      const last = history.at(-1)!
      if (last === 'Opened' && ['Blocked', 'Fixed', 'Reapproved'].includes(start)) history.push('Blocked')
      else if (last === 'Diagnosis' && start === 'Stuck') history.push('Stuck')
      else history.push(steps[last][2])
    }
    return history
  })
  const [media] = useState(() => matchMedia(native === 'phone' || native === 'tablet' ? 'all' : '(max-width:46rem)'))
  const [phone, narrow] = useState(media.matches)
  React.useEffect(() => {
    const update = () => narrow(media.matches)
    media.addEventListener('change', update)
    return () => media.removeEventListener('change', update)
  }, [media])
  const [desktop, expand] = useState(true)
  const [mobile, sheet] = useState(false)
  const [closed, fold] = useState<string[]>([])
  const [id, select] = useState('')
  const [page, full] = useState(false)
  const visible = phone ? mobile : desktop
  const show = phone ? sheet : expand
  const step = path.at(-1)!
  const [, action, next] = steps[step]
  const history = events(flow, path)
  const live = new Map(history.flat().map(row => [row[1], row]))
  const selected = live.get(id)
  const active = flow === 'alarm' && !path.includes('Cleared')
  const trigger = React.useRef<HTMLElement>(null)
  const heading = React.useRef<HTMLHeadingElement>(null)
  React.useLayoutEffect(() => {
    if (selected && (visible || page)) heading.current?.focus()
  }, [id, visible, page])
  function back() {
    if (page) full(false)
    else if (selected) {
      select('')
      requestAnimationFrame(() => document.getElementById('linked-' + id)?.focus())
    } else {
      show(false)
      requestAnimationFrame(() => trigger.current?.focus())
    }
  }
  function inspect(key: string, source?: HTMLElement) {
    if (source) trigger.current = source
    fold(closed.filter(group => group !== live.get(key)![0]))
    select(key)
    show(true)
  }
  const chat = React.useRef<HTMLDivElement>(null)
  const [sent, send] = useState<{step: string; text: string}[]>([])
  React.useLayoutEffect(() => {
    if (chat.current) showLatest(chat.current)
  }, [step, sent])
  function advance(route: string[]) {
    if (route.length <= path.length) send(sent.filter(m => route.length > 1 && route.includes(m.step)))
    select('')
    setPath(route)
  }
  function status(key: string) {
    const [group,, state] = live.get(key)!
    return <StatusChip state={active && group === 'Incidents' ? 'Alarm'
      : ['Passed', 'Merged', 'Done', 'Verified', 'Nominal', 'Published'].includes(state) ? 'Ended'
      : ['Stuck correction', 'Changes requested'].includes(state) ? 'Watch' : 'Routine'}>{state}</StatusChip>
  }
  const badge = active && <AlarmBadge priority={1} count="1 alarm" cause="Disk reserve" />
  const panel = <>
    {phone && selected && <Button onClick={() => { select(''); sheet(false) }}>Close</Button>}
    {!phone && <div className="row"><h2>Linked</h2><Button onClick={back}>{selected ? 'Back' : 'Collapse'}</Button></div>}
    {selected ? <>
      <h2 tabIndex={-1} ref={heading}>{selected[0]} · <RecordText>{id}</RecordText></h2>
      <div>{status(id)}</div>
      {history.flat().filter(row => row[1] === id).map((row, i) =>
        <p key={i}><strong>{row[2]}</strong> · <RecordText>{row[3]}</RecordText></p>)}
      <Button onClick={() => full(true)}>Open full page</Button>
    </> : groups.map(group => {
      const rows = [...live.values()].filter(row => row[0] === group)
      const open = !closed.includes(group)
      return <div className="stack" key={group}>
        <div className="row">
          <Button aria-expanded={open} onClick={() => fold(open ? [...closed, group] : closed.filter(g => g !== group))}>
            {open ? '−' : '+'} <Count label={group} n={rows.length} />
          </Button>
          {group === 'Incidents' && badge}
        </div>
        {open && rows.map(([, key]) => <div className="row" key={key}>
          <Button data-testid={'row-' + key} id={'linked-' + key} onClick={() => inspect(key)}><RecordText>{key + ' ↗'}</RecordText></Button>{status(key)}
        </div>)}
      </div>
    })}
  </>
  const Toggle = native ? LinkedButton : Button
  const Reply = native ? NativeComposer : Composer
  const PanelSheet = native && native !== 'mac' ? LinkedSheet : Sheet
  const workspace = (
    <div className="flow-demo" onKeyDown={e => {
      if (e.key === 'Escape' && (page || (visible && !phone))) back()
    }}>
      <SessionFrame device={native} title={flow === 'alarm' ? 'Protect the journal reserve' : 'Restore the board on reconnect'} tools={
        !page && <Toggle data-testid="toggle-linked" aria-expanded={visible} onClick={e => {
          trigger.current = e.currentTarget
          show(!visible)
        }}><Count label="Linked" n={live.size} />{active && <RecordText> · ▲ P1 High</RecordText>}</Toggle>
      }>
      {page && selected && <section className="cell">
        <Button onClick={back}>Back to Linked</Button>
        <h2 ref={heading} tabIndex={-1}>{selected[0]} · <RecordText>{id}</RecordText></h2>
        <div>{status(id)}</div>
        {['Releases', 'Deployments'].includes(selected[0]) && <code style={{ font: 'var(--tbhbdev-text-code-small)' }}>{digest}</code>}
        {history.map((rows, i) => rows.filter(row => row[1] === id).map(row =>
          <p key={i}><Stamp m={i * 5} /> · {row[2]} · <RecordText>{row[3]}</RecordText></p>))}
      </section>}
      <div style={{ display: page ? 'none' : 'grid', gridTemplateColumns: visible && !phone ? 'minmax(0, 3fr) minmax(0, 2fr)' : 'minmax(0, 1fr)', gap: 'var(--tbhbdev-space-16)' }}>
        <section className="stack session-chat">
          <div className="stream stack" role="log" aria-label="Conversation" ref={chat}>
            {path.map((stage, i) => {
              const [request, ...answers] = flow === 'alarm' && stage === 'Merged' ? correction : exchanges[stage]
              return <React.Fragment key={stage}>
                {request && <div className="personal"><Message speaker="You">{request}</Message></div>}
                {answers.map(([reply, index, title], j) => {
                  const row = index === undefined ? undefined : history[i][index]
                  return <div className="stack" key={j}>
                    <Message speaker="Agent">{reply} {stage === 'Done' && history[i][0][3]}</Message>
                    {row && <ContactCard kind={row[0].replace(/s$/, '')} id={row[1]} title={title ?? row[3]}
                      inspect={source => inspect(row[1], source)}>
                      {status(row[1])}{stage === 'Alarm' && badge}
                    </ContactCard>}
                  </div>
                })}
                {sent.filter(m => m.step === stage).map((m, n) =>
                  <div className="personal" key={n}><Message speaker="You">{m.text}</Message></div>)}
              </React.Fragment>
            })}
          </div>
          {!native && <div className="row" data-testid={step}>
            <Button primary onClick={() => advance(next === first ? [first] : [...path, next])}><RecordText>{action}</RecordText></Button>
            {step === 'Opened' && flow === 'issue' && <Button onClick={() => advance([...path, 'Blocked'])}>Request changes</Button>}
            {step === 'Diagnosis' && <Button onClick={() => advance([...path, 'Stuck'])}>Repeat finding on three heads</Button>}
            {path.length > 1 && <Button onClick={() => advance(path.slice(0, -1))}>Previous step</Button>}
          </div>}
          <Reply label="Reply" send={text => send([...sent, { step, text }])} />
        </section>
        {!page && visible && (phone ? <PanelSheet title="Linked" cancel={selected ? 'Back' : 'Close'} close={back}>{panel}</PanelSheet> : <SidePanel>{panel}</SidePanel>)}
      </div>
      </SessionFrame>
    </div>
  )
  return native ? workspace : <AppShell defaultCurrent="Session workspace" defaultCollapsed showHeading={false} counts={{ 'Active alarms': Number(active) }}>{workspace}</AppShell>
}
