// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Conversations screen with invented data. Everything on it can be used, but nothing reaches a server.
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton, AppShellRightPanel } from '@afakt/ui/AppShell'
import { Button } from '@afakt/ui/Button'
import { CountBadge } from '@afakt/ui/CountBadge'
import { LogViewer } from '@afakt/ui/LogViewer'
import { Select } from '@afakt/ui/Select'
import { StateChip } from '@afakt/ui/StateChip'
import { Tabs } from '@afakt/ui/Tabs'
import { TextArea } from '@afakt/ui/TextArea'
import '@afakt/ui/styles.css'
import { createContext, Fragment, useContext, useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import './conversations.mockup.css'

type Mark = 'Routine' | 'Watch' | 'Decision' | 'Unknown' | 'Ended'
type Linked = { id: string; kind: string; title: string; mark: Mark; state: string; facts: [string, string][]; text: string }

const LINKED: Linked[] = [
  { id: 'question', kind: 'Questions', title: 'May main skip tests too?', mark: 'Decision', state: 'Needs you', text: 'A pull can skip the tests that its change can’t break. On main, a skipped test could hide a fault until the next release.', facts: [['About', 'Skip tests that a change can’t break'], ['Asked by', 'Faster test results'], ['Waits since', '3 h']] },
  { id: 'request', kind: 'Requests', title: 'Read access to the build statistics', mark: 'Ended', state: 'Fulfilled', text: 'The audit needs the times of the last 500 test runs.', facts: [['Asked by', 'Audit of slow tests'], ['Answered by', 'You']] },
  { id: 'goal', kind: 'Work items', title: 'Test results within ten minutes', mark: 'Routine', state: 'Active', text: 'Done when half of all test runs end within ten minutes.', facts: [['Type', 'Goal'], ['Criteria', '0 of 2 hold'], ['Children', '2 of 12 done']] },
  { id: 'reuse', kind: 'Work items', title: 'Reuse more test results', mark: 'Ended', state: 'Done', text: 'Test runs use results of earlier runs when nothing below them changed.', facts: [['Goal', 'Test results within ten minutes'], ['Pull', '#412, merged']] },
  { id: 'skip', kind: 'Work items', title: 'Skip tests that a change can’t break', mark: 'Decision', state: 'Waits for you', text: 'The plan goes on after your answer.', facts: [['Goal', 'Test results within ten minutes'], ['Waits for', 'May main skip tests too?']] },
  { id: 'build', kind: 'Builds', title: 'Delete needless tests', mark: 'Routine', state: 'Working', text: 'The agent is comparing 38 tests with the ones that cover the same code.', facts: [['Work item', 'Delete needless tests'], ['Runs since', '12 min'], ['Attempt', '1']] },
  { id: 'report', kind: 'Artifacts', title: 'Where the 14 minutes go', mark: 'Ended', state: 'Version 2', text: 'Eight of the 14 minutes go to tests whose inputs didn’t change.', facts: [['From', 'Audit of slow tests'], ['Type', 'Report']] },
]
const LIST: [string, [string, Mark, string][]][] = [
  ['Needs you', [['Faster test results', 'Decision', '1 question']]],
  ['Working', [['Sign in with a passkey', 'Routine', '2 tasks']]],
  ['Idle', [['A new project for the phone app', 'Ended', 'Yesterday'], ['Why did the release wait?', 'Ended', 'Monday'], ['Names for the new commands', 'Ended', '8 Jan']]],
]
const VIEWS = ['This conversation', 'Compare test tools', 'Audit of slow tests']
const STAGES = ['Writing', 'Ready', 'Planning', 'Delivering', 'Verifying', 'Done']
// What each open item waits for, with the minutes so far and the limit of that wait. An item after another one has no limit of its own.
type Item = { id: string; title: string; stage: string; waits: string; min: number; limit: number; you?: boolean; after?: string }
const ITEMS: Item[] = [
  { id: 'skip', title: 'Skip tests that a change can’t break', stage: 'Planning', waits: 'You, to answer “May main skip tests too?”', min: 180, limit: 1440, you: true },
  { id: 'show', title: 'Show which tests a pull skipped', stage: 'Ready', waits: '', min: 0, limit: 0, after: 'skip' },
  { id: 'warn', title: 'Warn when a skipped test would have failed', stage: 'Ready', waits: '', min: 0, limit: 0, after: 'skip' },
  { id: 'keep', title: 'Keep test results for 30 days', stage: 'Ready', waits: 'Nothing. afakt hasn’t started the next step', min: 14, limit: 10 },
  { id: 'cache', title: 'Cache the compiled test tools', stage: 'Delivering', waits: 'A check of pull #418', min: 48, limit: 60 },
  { id: 'share', title: 'Share that cache between computers', stage: 'Ready', waits: '', min: 0, limit: 0, after: 'cache' },
  { id: 'split', title: 'Split the slow database tests', stage: 'Delivering', waits: 'A review of pull #421', min: 22, limit: 60 },
  { id: 'needless', title: 'Delete needless tests', stage: 'Delivering', waits: 'The agent that builds it', min: 12, limit: 120 },
  { id: 'random', title: 'Find tests that fail at random', stage: 'Delivering', waits: 'A free computer', min: 9, limit: 60 },
  { id: 'browser', title: 'Give the browser tests a job of their own', stage: 'Verifying', waits: 'The agent that verifies it', min: 4, limit: 60 },
]
const LOG = ['Reading the times of 500 test runs', 'Grouping 1,204 tests by what they need', 'Found 38 tests that cover the same code', 'Writing the report', 'Saved the report as version 2'].map((message, i) => ({ iso: `2026-01-15T18:0${i}:12Z`, message }))

// The questions for the operator, with the minutes left until the limit of each wait.
const ASKS: Record<string, { from: string; left: number; title: string; text: string; answers: [string, string] }> = {
  question: { from: 'Faster test results', left: 1260, title: 'May main skip tests too?', text: 'I’d say no. Main then still runs every test, and pulls get their results in about six minutes.', answers: ['Only pulls', 'Main too'] },
  passkey: { from: 'Sign in with a passkey', left: 120, title: 'May the old address still sign in?', text: 'I’d say no. A passkey belongs to one address, so people enroll again on the new one.', answers: ['New address only', 'Both for a week'] },
}

// The open items as they are now. An answer moves its item on, and in the calm state no wait is past its limit.
const itemsNow = (calm: boolean, answered: boolean) => ITEMS.map((i): Item => i.you && answered ? { ...i, waits: 'The agent that plans it', min: 1, limit: 60, you: false } : calm && i.min > i.limit ? { ...i, stage: 'Planning', waits: 'The agent that plans it', min: 3, limit: 60 } : i)
const over = (i: Item) => i.min > i.limit

// It holds the place of content that hasn't arrived, and claims no result and no count.
function Loading({ what }: { what: string }) {
  return <div className="skeleton" role="status" aria-label={`Loading ${what}`}><span /><span /><span /></div>
}

function Said({ by, children }: { by: string; children: ReactNode }) {
  return <article className="said" data-you={by === 'You' || undefined}><strong>{by}</strong><div>{children}</div></article>
}

// Each answer is one value, so every part of the screen shows the same. Unsent text is kept for each conversation. The attention line is the same above every composer.
const Shared = createContext<{ answers: Record<string, string>; setAnswer: (id: string, a: string) => void; drafts: Record<string, string>; setDraft: (to: string, text: string) => void; line: ReactNode }>(null!)

function useLinked() {
  const answer = useContext(Shared).answers.question
  return LINKED.map((l): Linked => !answer ? l : l.id === 'question' ? { ...l, mark: 'Ended', state: 'Answered' } : l.id === 'skip' ? { ...l, mark: 'Routine', state: 'Planning', text: 'The plan goes on with your answer.', facts: l.facts.slice(0, 1) } : l)
}

function Card({ id, open }: { id: string; open: (id: string) => void }) {
  const item = useLinked().find((l) => l.id === id)!
  return (
    <button type="button" className="card" onClick={() => open(id)}>
      <span className="quiet">{item.kind.replace(/s$/, '')}</span><strong>{item.title}</strong><StateChip state={item.mark}>{item.state}</StateChip>
    </button>
  )
}

function Composer({ to, busy, onSend, onStop }: { to?: string; busy?: boolean; onSend: (text: string) => void; onStop?: () => void }) {
  const { drafts, setDraft } = useContext(Shared)
  const key = to ?? ''
  const text = drafts[key] ?? ''
  return (
    <form className="composer" onSubmit={(e) => { e.preventDefault(); if (text.trim()) { setDraft(key, ''); onSend(text.trim()) } }}>
      <TextArea label={to ? `Message to ${to}` : 'First message'} rows={to ? 2 : 4} value={text} onChange={(e) => setDraft(key, e.target.value)} />
      <div className="bar">
        <span className="bar settings" data-first={!to || undefined}>
          <Select label="Agent profile" options={['Coordinator', 'Researcher', 'Reviewer']} defaultValue="Coordinator" />
          {to ? <span className="quiet">Project: afakt</span> : <Select label="Project" options={['No project', 'afakt', 'phone-app']} defaultValue="No project" />}
        </span>
        <span className="grow" />
        {busy && <Button type="button" onClick={onStop}>Stop</Button>}
        <Button primary disabled={!text.trim()}>{to ? 'Send' : 'Start'}</Button>
      </div>
    </form>
  )
}

function Question({ id = 'question' }: { id?: string }) {
  const { answers, setAnswer } = useContext(Shared)
  const ask = ASKS[id]!
  const answer = answers[id]
  return (
    <section className="ask" aria-label="A question for you">
      <div className="bar"><strong>{ask.title}</strong><span className="grow" /><StateChip state={answer ? 'Ended' : 'Decision'}>{answer ? 'Answered' : 'Needs you'}</StateChip></div>
      <p>{ask.text}</p>
      {answer ? <p className="quiet">Your answer: {answer}</p> : <div className="bar"><Button primary onClick={() => setAnswer(id, ask.answers[0])}>{ask.answers[0]}</Button><Button onClick={() => setAnswer(id, ask.answers[1])}>{ask.answers[1]}</Button></div>}
    </section>
  )
}

function Story({ open }: { open: (id: string) => void }) {
  return (
    <>
      <Said by="You"><p>The tests take too long. I want results within ten minutes.</p></Said>
      <Said by="Agent">
        <details><summary>Read 14 test reports and started an audit</summary><p className="quiet">afakt__tasks_create · Audit of slow tests · 2 s</p></details>
        <p>Half of all runs take over 14 minutes today. I wrote that down as a goal, and split the work into 12 items.</p>
        <Card id="goal" open={open} />
      </Said>
      <Said by="You"><p>Good. Start with whatever helps most.</p></Said>
      <Said by="Agent">
        <details><summary>Got 3 updates from afakt</summary><p className="quiet">Pull #412 merged · Audit of slow tests ended · A build started</p></details>
        <p>The first two items are done. Another one needs a decision from you.</p>
        <Card id="report" open={open} />
        <Question />
      </Said>
    </>
  )
}

const LATER: [string, string][] = [
  ['Which tests take the longest today?', 'The database tests take five minutes, and the browser tests four. Both run on every change, whatever it touches. The split of the database tests is in review.'],
  ['Can the browser tests run beside the others?', 'Yes. They need no database, so they can have a job of their own. That’s one of the items, and an agent is verifying it now.'],
  ['What about tests that fail at random?', 'A run that fails and then passes costs a second run. I count 31 such runs in the last two weeks, most of them in three tests. An item waits for a free computer to look into them.'],
  ['Keep me posted.', 'I will. The next thing to land is the cache of the compiled test tools, once the check of its pull has passed.'],
]

const FIRST = (
  <>
    <Said by="You"><p>The tests take too long. What could we do about it?</p></Said>
    <Said by="Agent">
      <details><summary>Read 14 files</summary><p className="quiet">Read · 14 files · 6 s</p></details>
      <p>Most of the time goes to tests whose inputs didn’t change. Reusing their earlier results would help most.</p>
    </Said>
    <Said by="You"><p>How much would that save?</p></Said>
    <Said by="Agent"><p>About five of the 14 minutes. I’m checking that against the last 50 runs, and</p></Said>
  </>
)
const COMPARE = (
  <>
    <Said by="Faster test results"><p>Compare three tools that pick the tests for a change. We need one that works with Bazel.</p></Said>
    <Said by="Compare test tools"><p>Two of the three work with Bazel. I’m trying both on the last 50 changes.</p></Said>
  </>
)
const OLD = <Said by="Agent"><p>Here’s what I found. Tell me if you want me to go on.</p></Said>

type Reply = 'working' | 'stopped' | 'interrupted' | 'idle'

// The messages of one conversation, with its composer. A message sent during a reply waits until the reply ends.
function Talk({ name, start, children, below }: { name: string; start: Reply; children: ReactNode; below?: ReactNode }) {
  const { line } = useContext(Shared)
  const [reply, setReply] = useState(start)
  const [sent, setSent] = useState<{ text: string; waits: boolean }[]>([])
  const busy = reply === 'working'
  const stop = () => {
    if (!sent.some((m) => m.waits)) setReply('stopped')
    setSent(sent.map((m) => ({ ...m, waits: false })))
  }
  const thread = useRef<HTMLDivElement>(null)
  // A chat opens at its newest message, and follows it.
  useLayoutEffect(() => { thread.current!.scrollTop = thread.current!.scrollHeight }, [sent, reply])
  return (
    <div className="chat">
      <div className="thread" ref={thread}>
        {children}
        {sent.filter((m) => !m.waits).map((m, i) => <Said key={i} by="You"><p>{m.text}</p></Said>)}
        {busy && <p className="quiet bar" role="status"><span className="spinner" aria-hidden="true" />Working for 40 s</p>}
        {reply === 'stopped' && <p className="quiet" role="status">You stopped this reply.</p>}
        {reply === 'interrupted' && <p><StateChip state="Watch">Interrupted</StateChip> The agent stopped in the middle of its reply. Your next message continues from here.</p>}
        {reply === 'idle' && <p className="quiet">Idle. Your next message continues with the same files and history.</p>}
        {sent.filter((m) => m.waits).map((m, i) => <Said key={i} by="You"><p>{m.text}</p><p className="quiet">Waits until this reply ends</p></Said>)}
      </div>
      <div className="foot">
        {line}
        <Composer to={name} busy={busy} onStop={stop} onSend={(text) => { setSent([...sent, { text, waits: busy }]); setReply('working') }} />
        {below}
      </div>
    </div>
  )
}

function Chat({ start, reply, later, open }: { start: string; reply: Reply; later: boolean; open: (id: string) => void }) {
  const [view, setView] = useState(start)
  const { line } = useContext(Shared)
  const switcher = (
    <div className="switcher" role="group" aria-label="Show">
      {VIEWS.map((v, i) => <button type="button" key={v} aria-pressed={v === view} onClick={() => setView(v)}>{v}<span className="quiet">{['', 'Conversation · working', 'Task · ended'][i]}</span></button>)}
    </div>
  )
  if (view === VIEWS[2]) return (
    <div className="chat">
      <div className="thread"><LogViewer lines={LOG} initialFollow /></div>
      <div className="foot">{line}<p className="quiet">A task takes no messages. Its result goes to Faster test results.</p>{switcher}</div>
    </div>
  )
  return view === VIEWS[1]
    ? <Talk key={view} name={view} start="working" below={switcher}>{COMPARE}</Talk>
    : (
      <Talk key={view} name="Faster test results" start={reply} below={switcher}>
        <Story open={open} />
        {later && LATER.map(([asked, said]) => <Fragment key={asked}><Said by="You"><p>{asked}</p></Said><Said by="Agent"><p>{said}</p></Said></Fragment>)}
      </Talk>
    )
}

const time = (min: number) => min < 60 ? `${min} min` : min < 1440 ? `${Math.floor(min / 60)} h${min % 60 ? ` ${min % 60} min` : ''}` : `${min / 1440} day`

// The items that need somebody come first, and then those that have used the most of their limit. What waits for another item follows it.
function Work({ calm, open }: { calm: boolean; open: (id: string) => void }) {
  const answered = !!useContext(Shared).answers.question
  const [stage, setStage] = useState('')
  const items = itemsNow(calm, answered)
  const rank = (i: Item) => (i.you ? 9 : 0) + i.min / i.limit
  const rows = items.filter((i) => !i.after).sort((a, b) => rank(b) - rank(a)).flatMap((i) => [i, ...items.filter((k) => k.after === i.id)]).filter((i) => !stage || i.stage === stage)
  const you = items.filter((i) => i.you).length
  const late = items.filter(over).length
  const next = Math.min(...items.filter((i) => i.limit && !over(i) && !i.you).map((i) => i.limit - i.min))
  return (
    <div className="work">
      <div className="bar"><span className="quiet">Goal</span><button type="button" className="name" onClick={() => open('goal')}>Test results within ten minutes</button><span className="quiet">0 of 2 criteria hold</span><span className="grow" /><span className="quiet">As of 14:05</span></div>
      <h2>{you || late ? [you && `${you} item needs you`, late && `${late}${you ? '' : ' item'} is past its limit`].filter(Boolean).join(', and ') : 'Nothing needs you, and every wait is within its limit'}</h2>
      <p className="quiet">The next limit is in {next} min.</p>
      <div className="stages" role="group" aria-label="Show only one stage">
        {STAGES.map((name) => {
          const here = items.filter((i) => i.stage === name)
          if (name === 'Done') return <div key={name}><span><strong>2</strong> {name}</span></div>
          return <button type="button" key={name} aria-pressed={name === stage} onClick={() => setStage(name === stage ? '' : name)}><span><strong>{here.length}</strong> {name}</span>{here.some((i) => i.you) && <StateChip state="Decision">Needs you</StateChip>}{here.some(over) && <StateChip state="Watch">Past limit</StateChip>}</button>
        })}
      </div>
      <div className="item head quiet" aria-hidden="true"><span>Work item</span><span>Waits for</span><span className="wait"><span>Limit</span></span><span>Time left</span></div>
      <ul>{rows.map((i) => (
        <li className="item" key={i.id} data-after={i.after} data-over={over(i) || undefined}>
          <span><button type="button" className="name" onClick={() => open(i.id)}>{i.title}</button>{!i.after && <span className="quiet">{i.stage}</span>}</span>
          <span>{!i.after ? i.waits : stage ? `“${items.find((k) => k.id === i.after)!.title}”` : <span className="quiet">The item above</span>}</span>
          <span className="wait" aria-hidden="true">{!i.after && <i style={{ width: `${Math.min(1.5, i.min / i.limit) / 1.5 * 100}%` }} />}</span>
          <span>{!i.after && <>{i.you ? <StateChip state="Decision">Needs you</StateChip> : over(i) && <StateChip state="Watch">Past limit</StateChip>}<span>{over(i) ? `${time(i.min - i.limit)} over` : `${time(i.limit - i.min)} left`}</span><span className="quiet">Limit {time(i.limit)}</span></>}</span>
        </li>
      ))}</ul>
    </div>
  )
}

// What needs the operator now. It has the most urgent thing, one button that opens it, and more behind a second one.
function Attention({ state, waiting, late, open, toWork, retry }: { state: 'read' | 'reading' | 'unreadable'; waiting: string[]; late: number; open: (id: string) => void; toWork: () => void; retry: () => void }) {
  const top = state === 'read' ? ASKS[waiting[0] ?? ''] : undefined
  if (state === 'read' && !top && !late) return null
  const past = state === 'read' && late > 0 && <button type="button" className="late" onClick={toWork}>{late} <span className="wide">item </span>past <span className="wide">its </span>limit</button>
  return (
    <section className="attention" aria-label="What needs attention" data-quiet={(state === 'read' && !top) || undefined}>
      {state === 'reading' && <span className="quiet">Reading what waits for you</span>}
      {state === 'unreadable' && <>
        <StateChip state="Unknown">Unknown</StateChip>
        <span className="what">afakt can’t read what waits for you. Last read at 14:05.</span>
        <Button type="button" onClick={retry}>Try again</Button>
      </>}
      {top && <>
        <StateChip state="Decision">Needs you</StateChip>
        <span className="what">
          <strong>{top.title}</strong>
          <span className="meta quiet">{top.from !== MAIN && <span className="from">{top.from}</span>}<span>{time(top.left)} left</span>{past}</span>
        </span>
        <Button type="button" aria-label={`Open “${top.title}”`} onClick={() => open(waiting[0]!)}>Open</Button>
        {waiting.length > 1 && <Button type="button" aria-label={`${waiting.length - 1} more, show all that waits for you`} onClick={() => open('waiting')}>{waiting.length - 1} more</Button>}
      </>}
      {!top && past}
    </section>
  )
}

function Panel({ shown, waiting, back, close, open }: { shown: string; waiting: string[]; back: () => void; close: boolean; open: (id: string) => void }) {
  const linked = useLinked()
  const { answers } = useContext(Shared)
  const way = <div><Button onClick={back}>{close ? 'Close' : 'Back'}</Button></div>
  if (shown === 'waiting') return (
    <div className="linked">
      {way}
      <h2>Waits for you</h2>
      {!waiting.length && <p className="quiet">Nothing waits for you.</p>}
      <section>{waiting.map((id) => (
        <button type="button" className="link" key={id} onClick={() => open(id)}><span>{ASKS[id]!.title}</span><span className="quiet">{ASKS[id]!.from} · {time(ASKS[id]!.left)} left</span></button>
      ))}</section>
    </div>
  )
  const work = ITEMS.find((i) => i.id === shown)
  const ask = ASKS[shown]
  const item = linked.find((l) => l.id === shown)
    ?? (work && { ...work, kind: 'Work items', mark: 'Routine' as const, state: work.stage, text: 'Part of the goal “Test results within ten minutes”.', facts: [['Waits for', work.after ? ITEMS.find((i) => i.id === work.after)!.title : work.waits]] })
    ?? (ask && { id: shown, kind: 'Questions', title: ask.title, mark: answers[shown] ? 'Ended' as const : 'Decision' as const, state: answers[shown] ? 'Answered' : 'Needs you', text: 'A question of another conversation.', facts: [['Asked by', ask.from], ['Waits since', '1 h']] })
  if (item) return (
    <div className="linked">
      {way}
      <span className="quiet">{item.kind.replace(/s$/, '')}</span>
      <h2>{item.title}</h2>
      <div><StateChip state={item.mark}>{item.state}</StateChip></div>
      <p>{item.text}</p>
      {ASKS[item.id] && <Question id={item.id} />}
      <dl className="facts">{item.facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
      <a href="#workspace">Open full page</a>
    </div>
  )
  return (
    <div className="linked">
      <h2>Linked</h2>
      {[...new Set(linked.map((l) => l.kind))].map((kind) => (
        <section key={kind}><h3>{kind}</h3>{linked.filter((l) => l.kind === kind).map((l) => (
          <button type="button" className="link" key={l.id} onClick={() => open(l.id)}><span>{l.title}</span><StateChip state={l.mark}>{l.state}</StateChip></button>
        ))}</section>
      ))}
    </div>
  )
}

function Conversations({ current, loading, groups, pick }: { current: string; loading: boolean; groups: typeof LIST; pick: (name: string) => void }) {
  return (
    <nav className="list" aria-label="Conversations">
      <Button primary onClick={() => pick('')}>New conversation</Button>
      {loading ? <Loading what="the conversations" /> : groups.filter(([, items]) => items.length).map(([group, items]) => (
        <section key={group}><h2>{group}</h2>{items.map(([name, , note]) => (
          <button type="button" key={name} aria-current={name === current ? 'page' : undefined} onClick={() => pick(name)}><span>{name}</span><span className="quiet">{note}</span></button>
        ))}</section>
      ))}
    </nav>
  )
}

const MAIN = 'Faster test results'

export default function ConversationsScreen() {
  const state = new URLSearchParams(window.location.search).get('state')
  const narrow = (width: string) => window.matchMedia(`(max-width: ${width})`).matches
  const first = state === 'first'
  const loading = state === 'loading'
  const [current, setCurrent] = useState(state === 'new' ? '' : MAIN)
  const [started, setStarted] = useState<{ name: string; text: string }[]>([])
  const [list, setList] = useState(state === 'list' || !narrow('66rem'))
  // What the right panel shows, after what led there.
  const [trail, setTrail] = useState(state === 'record' ? ['build'] : state === 'two' ? ['waiting'] : [])
  const shown = trail[trail.length - 1] ?? ''
  const opens = state === 'record' || state === 'two'
  const [panel, setPanel] = useState(!opens && !narrow('82rem'))
  // On a phone, the shell opens a panel only after the page has loaded.
  useEffect(() => { if (opens) setPanel(true) }, [opens])
  const calm = state === 'calm' || state === 'quiet'
  const [answers, setAnswers] = useState<Record<string, string>>(calm ? { question: 'Only pulls' } : {})
  const [readable, setReadable] = useState(state !== 'unknown')
  // A screen reader hears what's new once. The time left counts down without a word.
  const [news, setNews] = useState('')
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const open = (id: string) => { setTrail([id]); setPanel(true) }
  // By the time left. The second conversation asks only in the state that shows two.
  const waiting = (state === 'two' ? ['question', 'passkey'] : ['question']).filter((id) => !answers[id]).sort((a, b) => ASKS[a]!.left - ASKS[b]!.left)
  const others = waiting.filter((id) => ASKS[id]!.from !== current).length
  const total = new Set(waiting.map((id) => ASKS[id]!.from)).size
  const mine = waiting.filter((id) => ASKS[id]!.from === current).length
  const late = current === MAIN ? itemsNow(calm, !!answers.question).filter((i) => over(i) && !i.you).length : 0
  const count = (n: number) => first || loading ? null : !readable ? <span className="quiet">?</span> : n > 0 && <CountBadge value={n} />
  const tabCount = first || loading ? '' : !readable ? '?' : mine ? String(mine) : ''
  useEffect(() => {
    const n = first || loading ? '' : !readable ? '?' : total ? String(total) : ''
    document.title = `${n && `(${n}) `}Conversations · afakt`
  }, [first, loading, readable, total])
  const toWork = () => [...document.querySelectorAll<HTMLElement>('.main [role="tab"]')].pop()?.focus()
  const retry = () => { setReadable(true); setNews(waiting.map((id) => `Needs you: ${ASKS[id]!.title}`).join('. ')) }
  const line = !first && <Attention state={loading ? 'reading' : readable ? 'read' : 'unreadable'} waiting={waiting} late={late} open={open} toWork={toWork} retry={retry} />
  const own = started.find((c) => c.name === current)
  const linked = current === MAIN && !first
  const passkeyAsks = waiting.includes('passkey')
  const working: typeof LIST[0][1] = [...started.map((c): [string, Mark, string] => [c.name, 'Routine', 'Just now']), ...(first || answers.question ? [[MAIN, 'Routine', 'Now'] as [string, Mark, string]] : []), ...(first ? [] : LIST[1]![1].filter(([name]) => !passkeyAsks || name !== ASKS.passkey!.from))]
  const needs: typeof LIST[0][1] = first ? [] : [...(passkeyAsks ? [[ASKS.passkey!.from, 'Decision', '1 question'] as [string, Mark, string]] : []), ...(answers.question ? [] : LIST[0]![1])]
  const groups: typeof LIST = [['Needs you', needs], ['Working', working], LIST[2]!]
  const begin = (text: string) => {
    const short = text.split('\n')[0]!.slice(0, 40)
    const name = [short, ...[2, 3, 4, 5, 6, 7, 8, 9].map((n) => `${short} (${n})`)].find((n) => !groups.some(([, items]) => items.some(([other]) => other === n)))!
    setStarted([{ name, text }, ...started])
    setCurrent(name)
  }
  const pick = (name: string) => { setCurrent(name); setTrail([]); if (narrow('42rem')) setList(false) }
  const reply: Reply = state === 'interrupted' ? 'interrupted' : 'working'
  let middle = <Talk key={current} name={current} start="idle"><Said by="You"><p>{current}</p></Said>{OLD}</Talk>
  if (loading) middle = <div className="chat"><div className="thread"><Loading what="the messages" /></div><div className="foot">{line}</div></div>
  else if (!current) middle = <div className="new"><h2>What do you want to do?</h2><p className="quiet">Ask something, plan work, or start a project.</p>{line}<Composer onSend={begin} /></div>
  else if (own) middle = <Talk key={current} name={current} start="working"><Said by="You"><p>{own.text}</p></Said></Talk>
  else if (first && current === MAIN) middle = <Talk key={current} name={current} start="working">{FIRST}</Talk>
  else if (linked) middle = (
    <Tabs key={current} label="Views" defaultValue={state === 'work' || state === 'calm' ? 'Work' : 'Chat'} items={{
      Chat: <Chat start={state === 'task' ? VIEWS[2]! : state === 'sub' ? VIEWS[1]! : VIEWS[0]!} reply={reply} later={state === 'scrolled' || state === 'two'} open={open} />,
      Work: <Work calm={calm} open={open} />,
    }} />
  )
  return (
    <Shared.Provider value={{ answers, setAnswer: (id, a) => setAnswers({ ...answers, [id]: a }), drafts, setDraft: (to, text) => setDrafts({ ...drafts, [to]: text }), line }}>
      <AppShell>
        <AppShellHeader><AppShellPanelButton panel="left" label="Navigation" /><strong>afakt</strong><span className="grow" />{linked && <AppShellPanelButton panel="right" label="Linked" />}</AppShellHeader>
        <AppShellLeftPanel label="Navigation" defaultOpen={!narrow('96rem')}>
          <div className="nav">{['Conversations', 'Server', 'Workers', 'LLM profiles'].map((n, i) => <a key={n} href="#workspace" aria-current={i ? undefined : 'page'}>{n}{!i && count(total)}</a>)}</div>
        </AppShellLeftPanel>
        <AppShellContent>
          <span className="said-once" role="status">{news}</span>
          <div className="conversations" data-list={list || undefined}>
            {list && <Conversations current={current} loading={loading} groups={groups} pick={pick} />}
            <div className="main" style={tabCount ? { '--work-count': `"${tabCount}"`, '--work-count-name': tabCount === '?' ? '", unknown"' : `", ${tabCount} needs you"` } as CSSProperties : undefined}>
              <div className="bar title"><Button aria-expanded={list} aria-label={`${list ? 'Hide list' : 'Conversations'}${first || loading ? '' : !readable ? ', others unknown' : others ? `, other conversations that need you: ${others}` : ''}`} onClick={() => setList(!list)}>{list ? 'Hide list' : 'Conversations'} {count(others)}</Button><h1>{current || 'New conversation'}</h1></div>
              {middle}
            </div>
          </div>
        </AppShellContent>
        {!first && (
          <AppShellRightPanel label={linked ? 'Linked' : 'Waits for you'} open={panel && (linked || !!shown)} onOpenChange={setPanel}>
            {loading ? <Loading what="the linked records" /> : <Panel shown={shown} waiting={waiting} close={!linked && trail.length < 2} back={() => setTrail(trail.slice(0, -1))} open={(id) => setTrail([...trail, id])} />}
          </AppShellRightPanel>
        )}
      </AppShell>
    </Shared.Provider>
  )
}
