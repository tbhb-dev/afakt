import { ArrowUpIcon } from '@radix-ui/react-icons'
import React, { useState } from 'react'
import { Button } from '@afakt/ui'
import { SidePanel } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { Composer, Message, showLatest } from '@afakt/ui'
import { InteractionPatternsCount as Count, Sheet } from '@afakt/fixtures'
import { AppShell } from '@afakt/ui'
import { Preview } from '../../../../platforms/ios/stories/preview'
import { TimeZoneProvider } from '@afakt/ui'
import { SbC58IdeaToPlanInChatChecks as checks, SbC58IdeaToPlanInChatEdit as edit, SbC58IdeaToPlanInChatIdea as idea, SbC58IdeaToPlanInChatIssues as issues, SbC58IdeaToPlanInChatOptions as options, SbC58IdeaToPlanInChatQuestion as question, SbC58IdeaToPlanInChatTitle as title } from '@afakt/fixtures'
import { LinkedButton, LinkedSheet, SessionFrame } from '../../screens/native-controls'
import '../../screens/native-session.css'

export default {
  title: 'Experiences/Intent/Journeys/From idea to plan',
  parameters: { layout: 'fullscreen' },
}

function Session({ device }: { device?: 'mac' | 'phone' }) {
  const native = Boolean(device)
  const [media] = useState(() => matchMedia('(max-width:46rem)'))
  const [small, resize] = useState(media.matches)
  React.useEffect(() => {
    const update = () => resize(media.matches)
    media.addEventListener('change', update)
    return () => media.removeEventListener('change', update)
  }, [media])
  const phone = small || device === 'phone'
  const [toggle, flip] = useState(false)
  const visible = phone ? toggle : !toggle
  const [draft, write] = useState(idea)
  const [request, start] = useState('')
  const [choice, select] = useState('')
  const [other, specify] = useState('')
  const [answer, submit] = useState('')
  const [revision, revise] = useState('')
  const [declined, decline] = useState(false)
  const [initialDecline, remember] = useState(false)
  const [accepted, admit] = useState(false)
  const chat = React.useRef<HTMLDivElement>(null)
  React.useLayoutEffect(() => {
    if (chat.current) showLatest(chat.current)
  }, [request, answer, revision, declined, accepted])
  const unsupported = request && draft.trim() && !/scroll/i.test(draft)
  const reply = choice === 'other' ? other : choice
  const members = issues.slice(0, revision ? 2 : 3)
  const Toggle = native ? LinkedButton : Button
  const Panel = device === 'phone' ? LinkedSheet : Sheet
  const [detail, inspect] = useState('')
  const linked = <>
    {!accepted && <p>Accept a plan to link it and its issues here.</p>}
    <Count label="Plan" n={Number(accepted)} />
    {accepted && <div className="row"><Button aria-expanded={detail === title} onClick={() => inspect(detail === title ? '' : title)}>{title}</Button>
      <StatusChip state="Routine">Active</StatusChip>
      {detail === title && <p>{answer}</p>}</div>}
    <Count label="Issues" n={accepted ? members.length : 0} />
    {accepted && members.map((issue, i) => <div className="row" key={issue}>
      <Button aria-expanded={detail === issue} onClick={() => inspect(detail === issue ? '' : issue)}>{issue}</Button>
      <StatusChip state="Routine">Open</StatusChip>
      {detail === issue && <p>{checks[i]}</p>}
    </div>)}
  </>
  function send(text: string) {
    if (!request) start(text)
    else {
      remember(declined)
      revise(text)
      decline(false)
    }
    write('')
  }
  const person = (text: string) => <div className="personal"><Message speaker="You">{text}</Message></div>
  function card(changed: boolean) {
    const current = changed === Boolean(revision)
    const count = changed ? 2 : 3
    return <article className="cell">
      <div className="signal">Plan · {!current ? 'Superseded' : accepted ? 'Admitted' : declined ? 'Declined' : changed ? 'Revised' : 'Proposed'}</div>
      <h2>{title}</h2>
      <p>You wrote “{request}”</p>
      <p><strong>Outcome</strong> · Reopen the last board after checking access. If access changed, follow your instruction “{answer}”</p>
      <div><strong>Acceptance tests</strong>{checks.slice(0, count).map(test => <p key={test}>◇ {test}</p>)}</div>
      <div><strong>Issues to file</strong>{issues.slice(0, count).map(issue => <p key={issue}>◇ {issue}</p>)}</div>
      {changed && <p><strong>Removed</strong> · <s>{checks[2]}</s> I also dropped the issue to save the scroll position.</p>}
    </article>
  }
  const workspace = <div className="flow-demo">
    <SessionFrame device={device} title="Board recovery" tools={
      <Toggle aria-expanded={visible} onClick={() => flip(!toggle)}><Count label="Linked" n={accepted ? members.length + 1 : 0} /></Toggle>
    }>
      <div style={{ display: 'grid', gridTemplateColumns: visible && !phone ? 'minmax(0,3fr) minmax(0,2fr)' : 'minmax(0,1fr)', gap: 'var(--tbhbdev-space-16)' }}>
        <section className="session-chat stack">
          <div className="stream stack" role="log" aria-label="Conversation" ref={chat}>
            {!request && <Message speaker="Agent">What would you like to change in Sky Route?</Message>}
            {request && <>{person(request)}<Message speaker="Agent">{answer ? question : "I need a fallback before I draft the plan."}</Message></>}
            {request && !answer && <fieldset className="stack">
              <legend>{question}</legend>
              {[...options, 'other'].map(option => <label key={option} style={{ display: 'flex', gap: 'var(--tbhbdev-space-8)', alignItems: 'center' }}>
                <input style={{ width: 'auto', flex: 'none' }} type="radio" name="fallback" checked={choice === option} onChange={() => select(option)} />
                {option === 'other' ? 'Something else' : option}
              </label>)}
              {choice === 'other' && <label>Your fallback<textarea value={other} onChange={e => specify(e.target.value)} /></label>}
              <Button primary disabled={!reply.trim()} onClick={() => submit(reply)}>Submit</Button>
            </fieldset>}
            {answer && <>{person(answer)}<Message speaker="Agent">Here’s my proposed scope. You can drop the scroll position test in chat.</Message>{card(false)}</>}
            {(initialDecline || (declined && !revision)) && <>{person('Decline this plan.')}<Message speaker="Agent">What should I change? I haven’t filed anything.</Message></>}
            {revision && <>{person(revision)}<Message speaker="Agent">I kept board recovery and the access check.</Message>{card(true)}</>}
            {declined && revision && <>{person('Decline this plan.')}<Message speaker="Agent">What should I change about board recovery or the access check?</Message>
              <Button onClick={() => { decline(false); revise(''); remember(false); submit('') }}>Change the fallback</Button></>}
            {accepted && <>{person('Accept the plan.')}<Message speaker="Agent">I admitted the plan and filed the issues. Check their status in Linked.</Message></>}
          </div>
          {answer && !accepted && !declined && <div className="row">
            <Button primary onClick={() => admit(true)}>Accept plan</Button>
            <Button onClick={() => decline(true)}>Decline</Button>
          </div>}
          {!accepted && (!request || (answer && !revision)) && <>
            {request && <Button onClick={() => write(edit)}>Drop the scroll position test</Button>}
            {unsupported && <small role="status">This example supports dropping the scroll position test. Choose the suggested edit above.</small>}
            {native ? <form className="native-reply" onSubmit={e => { e.preventDefault(); send(draft) }}>
              <textarea rows={4} aria-label="Message" value={draft} onChange={e => write(e.target.value)} />
              <button aria-label="Send" disabled={!draft.trim() || Boolean(unsupported)}><ArrowUpIcon /></button>
            </form> : <Composer busy={Boolean(unsupported)} label={request ? 'Edit scope' : 'Your idea'} value={draft} onDraft={write} send={send} />}
          </>}
        </section>
        {visible && (phone ? <Panel title="Linked" cancel="Close" close={() => flip(false)}>{linked}</Panel>
          : <SidePanel><h2>Linked</h2>{linked}</SidePanel>)}
      </div>
    </SessionFrame>
  </div>
  if (!native) return <AppShell defaultCurrent="Session workspace" defaultCollapsed showHeading={false}>{workspace}</AppShell>
  const screen = <div className="native-session">{workspace}</div>
  return <TimeZoneProvider>{device === 'phone' ? <Preview page="session">{screen}</Preview> : screen}</TimeZoneProvider>
}

export const Web = { render: () => <Session /> }
export const Phone = { ...Web, globals: { viewport: { value: 'mobile1', isRotated: false } } }
export const Mac = { name: 'macOS', render: () => <Session device="mac" /> }
export const IPhone = { name: 'iPhone', render: () => <Session device="phone" /> }
