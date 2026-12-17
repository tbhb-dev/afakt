import { RecordText } from '../../../../_lib/record-text'
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { BellIcon, LockClosedIcon } from '@radix-ui/react-icons'
import { arrival, incident, result, verified } from '../../../../_lib/fixtures/sb-c59-notification-to-decision'
import { change, turns } from '../../../../_lib/fixtures/sb-c55-session-workspace-edge-states'
import { Time, TimeZoneProvider } from '../../../../_lib/time'
import { AlarmBadge } from '../../../../components/alarm-badge'
import { Button } from '../../../../components/button'
import { SidePanel } from '../../../../components/side-panel'
import { StatusChip } from '../../../../components/status-chip'
import { ContactCard, Message, showLatest } from '../../../../patterns/conversation'
import { Count } from '../../../../patterns/interaction-patterns'
import { Preview } from '../../../../platforms/ios/stories/preview'
import { LinkedButton, LinkedSheet, NativeComposer, SessionFrame } from '../../screens/native-controls'
import '../../../../_lib/disabled.css'
import '../../screens/native-session.css'
import './notification-to-decision.css'

export default {
  title: 'Experiences/Intent/Journeys/From a notification to a decision',
  parameters: { layout: 'fullscreen' },
}

type Stage = 'notice' | 'review' | 'deploying' | 'update' | 'verified' | 'declined'

function Journey({ device, alarm = false }: { device: 'phone' | 'mac'; alarm?: boolean }) {
  const [stage, set] = useState<Stage>('notice')
  const [wide] = useState(() => matchMedia('(min-width: 64rem)'))
  const [desktop, resize] = useState(device === 'mac' && wide.matches)
  const [linked, show] = useState(desktop)
  const [messages, send] = useState<{ text: string; stage: Stage }[]>([])
  const stream = useRef<HTMLDivElement>(null)
  const target = useRef<HTMLDivElement>(null)
  const initial = stage === 'notice'
  const done = stage === 'verified'
  const waiting = stage === 'review'
  const declined = stage === 'declined'

  useEffect(() => {
    if (device === 'phone') return
    const changeSize = () => { resize(wide.matches); show(wide.matches) }
    wide.addEventListener('change', changeSize)
    return () => wide.removeEventListener('change', changeSize)
  }, [device, wide])

  useEffect(() => {
    if (stage !== 'deploying') return
    const timer = window.setTimeout(() => set('update'), 4000)
    return () => clearTimeout(timer)
  }, [stage])

  useLayoutEffect(() => {
    if (initial) return
    if (waiting || done) target.current?.focus({ preventScroll: true })
    showLatest(stream.current!)
  }, [stage])
  useLayoutEffect(() => {
    if (stream.current) showLatest(stream.current)
  }, [messages])

  function replies(...stages: Stage[]) {
    return messages.map((message, i) => stages.includes(message.stage)
      ? <Message key={i} speaker="You">{message.text}</Message> : null)
  }

  const notice = <button className="decision-notice" onClick={() => set(initial ? 'review' : 'verified')}>
    <span><BellIcon /> Sky Route <Time iso={initial ? arrival : verified} /></span>
    <strong>{alarm ? <RecordText>Time Sensitive · P1 High alarm</RecordText> : initial
      ? 'Approval needed: ' + change.title : 'Live version verified · Board recovery'}</strong>
    {alarm && 'Open to review the incident.'}
  </button>
  const status = alarm ? <AlarmBadge priority={1} count="Active" cause={incident} />
    : <StatusChip state={waiting ? 'Decision' : done || declined ? 'Ended' : 'Routine'}>
      {waiting ? 'Waiting' : done ? 'Verified' : declined ? 'Declined' : 'In progress'}
    </StatusChip>
  const panel = <div className="stack">
    {desktop && <h2>Linked</h2>}
    <span className="signal">Change · {change.id}</span>
    <strong>{change.title}</strong>
    <div>{status}</div>
    <p>{change.evidence}</p>
  </div>
  const screen = <div className="decision-device native-session" data-device={device}>
    {initial ? <div className="decision-arrival">
      {device === 'phone' && <div className="decision-clock"><LockClosedIcon /><Time iso={arrival} /></div>}
      {notice}
    </div> : <>
      {stage === 'update' && notice}
      <div className="flow-demo">
        <SessionFrame device={device} title="Board recovery" tools={
          <LinkedButton aria-expanded={linked} onClick={() => show(!linked)}><Count label="Linked" n={1} /></LinkedButton>
        }>
          <div className={desktop && linked ? 'pairing' : 'stack'}>
            <section className="stack session-chat">
              <div className="stream stack" role="log" aria-label="Conversation" ref={stream}>
                {turns.long.map((text, i) => <Message key={i} speaker={i % 2 ? 'Agent' : 'You'}>{text}</Message>)}
                <Message speaker="You">{turns.approval[0]}</Message>
                <div className="stack decision-target" tabIndex={-1} ref={waiting ? target : undefined}>
                  <Message speaker="Agent">{alarm
                    ? 'I paused the rollout. Disable board recovery until the access check passes.'
                    : turns.approval[1]}</Message>
                  <ContactCard {...change} inspect={() => show(true)}>
                    {status}
                    {waiting && !alarm && <>
                      <Button primary onClick={() => set('deploying')}>Approve</Button>
                      <Button onClick={() => set('declined')}>Decline</Button>
                    </>}
                  </ContactCard>
                </div>
                {replies('review')}
                {!waiting && <Message speaker="You">{declined ? 'Declined' : 'Approved'}</Message>}
                {!waiting && !declined && <Message speaker="Agent">I started deploying web 3.8.2 to production.</Message>}
                {replies('deploying', 'update', 'declined')}
                {done && <div className="decision-target" tabIndex={-1} ref={target}><Message speaker="Agent">{result}</Message></div>}
                {replies('verified')}
              </div>
              <NativeComposer label="Reply" send={text => send([...messages, { text, stage }])} />
            </section>
            {linked && (desktop ? <SidePanel>{panel}</SidePanel>
              : <LinkedSheet cancel="Close" close={() => show(false)}>{panel}</LinkedSheet>)}
          </div>
        </SessionFrame>
      </div>
    </>}
  </div>
  return <TimeZoneProvider>{device === 'phone' ? <Preview page="session">{screen}</Preview> : screen}</TimeZoneProvider>
}

export const Phone = { name: 'iPhone · Approval', render: () => <Journey device="phone" /> }
export const Mac = { name: 'macOS · Approval', render: () => <Journey device="mac" /> }
export const PhoneAlarm = { name: 'iPhone · Alarm', render: () => <Journey device="phone" alarm /> }
export const MacAlarm = { name: 'macOS · Alarm', render: () => <Journey device="mac" alarm /> }
