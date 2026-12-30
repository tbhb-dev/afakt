// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Conversations screen with invented data. Everything on it can be used, but nothing reaches a server.
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton, AppShellRightPanel } from '@afakt/ui/AppShell'
import { Button } from '@afakt/ui/Button'
import { LogViewer } from '@afakt/ui/LogViewer'
import { Select } from '@afakt/ui/Select'
import { StateChip } from '@afakt/ui/StateChip'
import { Tabs } from '@afakt/ui/Tabs'
import { TextArea } from '@afakt/ui/TextArea'
import '@afakt/ui/styles.css'
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import './conversations.mockup.css'

type Mark = 'Routine' | 'Watch' | 'Decision' | 'Unknown' | 'Ended'
type Linked = { id: string; kind: string; title: string; mark: Mark; state: string; facts: [string, string][]; text: string }

const LINKED: Linked[] = [
  { id: 'question', kind: 'Questions', title: 'May main skip tests too?', mark: 'Decision', state: 'Needs you', text: 'A pull request can skip the tests that its change can’t break. On main, a skipped test could hide a fault until the next release.', facts: [['About', 'Skip tests that a change can’t break'], ['Asked by', 'Faster test results'], ['Waits since', '4 min']] },
  { id: 'request', kind: 'Requests', title: 'Read access to the build statistics', mark: 'Ended', state: 'Fulfilled', text: 'The audit needs the times of the last 500 test runs.', facts: [['Asked by', 'Audit of slow tests'], ['Answered by', 'You']] },
  { id: 'goal', kind: 'Work items', title: 'Test results within ten minutes', mark: 'Routine', state: 'Active', text: 'Done when half of all test runs end within ten minutes.', facts: [['Type', 'Goal'], ['Children', '1 of 3 done'], ['Now', '14 min']] },
  { id: 'reuse', kind: 'Work items', title: 'Reuse more test results', mark: 'Ended', state: 'Done', text: 'Test runs use results of earlier runs when nothing below them changed.', facts: [['Goal', 'Test results within ten minutes'], ['Pull request', '#412, merged']] },
  { id: 'skip', kind: 'Work items', title: 'Skip tests that a change can’t break', mark: 'Decision', state: 'Waits for you', text: 'The plan is approved. The build starts after your answer.', facts: [['Goal', 'Test results within ten minutes'], ['Waits for', 'May main skip tests too?']] },
  { id: 'build', kind: 'Builds', title: 'Delete needless tests', mark: 'Routine', state: 'Working', text: 'The agent is comparing 38 tests with the ones that cover the same code.', facts: [['Work item', 'Delete needless tests'], ['Runs since', '12 min'], ['Attempt', '1']] },
  { id: 'report', kind: 'Artifacts', title: 'Where the 14 minutes go', mark: 'Ended', state: 'Version 2', text: 'Eight of the 14 minutes go to tests whose inputs didn’t change.', facts: [['From', 'Audit of slow tests'], ['Type', 'Report']] },
]
const LIST: [string, [string, Mark, string][]][] = [
  ['Needs you', [['Faster test results', 'Decision', '1 question']]],
  ['Working', [['Sign in with a passkey', 'Routine', '2 tasks']]],
  ['Idle', [['A new project for the phone app', 'Ended', 'Yesterday'], ['Why did the release wait?', 'Ended', 'Monday'], ['Names for the new commands', 'Ended', '8 Jan']]],
]
const VIEWS = ['This conversation', 'Compare test tools', 'Audit of slow tests']
const STAGES = ['Plan', 'Build', 'Review', 'Merge', 'Done']
const RACE: [string, number, string][] = [['Reuse more test results', 4, 'Done'], ['Skip tests that a change can’t break', 0, 'Waits for you'], ['Delete needless tests', 1, 'Working']]
const LOG = ['Reading the times of 500 test runs', 'Grouping 1,204 tests by what they need', 'Found 38 tests that cover the same code', 'Writing the report', 'Saved the report as version 2'].map((message, i) => ({ iso: `2026-01-15T18:0${i}:12Z`, message }))

// It holds the place of content that hasn't arrived, and claims no result and no count.
function Loading({ what }: { what: string }) {
  return <div className="skeleton" role="status" aria-label={`Loading ${what}`}><span /><span /><span /></div>
}

function Said({ by, children }: { by: string; children: ReactNode }) {
  return <article className="said" data-you={by === 'You' || undefined}><strong>{by}</strong><div>{children}</div></article>
}

function Card({ id, open }: { id: string; open: (id: string) => void }) {
  const item = LINKED.find((l) => l.id === id)!
  return (
    <button type="button" className="card" onClick={() => open(id)}>
      <span className="quiet">{item.kind.replace(/s$/, '')}</span><strong>{item.title}</strong><StateChip state={item.mark}>{item.state}</StateChip>
    </button>
  )
}

function Composer({ to, busy, first }: { to?: string; busy?: boolean; first?: boolean }) {
  const [text, setText] = useState('')
  const [sent, setSent] = useState('')
  return (
    <form className="composer" onSubmit={(e) => { e.preventDefault(); if (text.trim()) { setSent(text); setText('') } }}>
      {sent && <p className="quiet" role="status">{busy ? 'The agent reads this after its current step' : 'Sent'}: {sent}</p>}
      <TextArea label={to ? `Message to ${to}` : 'First message'} rows={first ? 4 : 2} value={text} onChange={(e) => setText(e.target.value)} />
      <div className="bar">
        <span className="bar settings" data-first={first}>
          <Select label="Agent profile" options={['Coordinator', 'Researcher', 'Builder']} defaultValue="Coordinator" />
          <Select label="Project" options={['No project', 'afakt', 'phone-app']} defaultValue={first ? 'No project' : 'afakt'} />
        </span>
        <span className="grow" />
        {busy && <Button type="button">Stop</Button>}
        <Button primary disabled={!text.trim()}>{first ? 'Start' : 'Send'}</Button>
      </div>
    </form>
  )
}

function Question() {
  const [answer, setAnswer] = useState('')
  return (
    <section className="ask" aria-label="A question for you">
      <div className="bar"><strong>May main skip tests too?</strong><span className="grow" /><StateChip state={answer ? 'Ended' : 'Decision'}>{answer ? 'Answered' : 'Needs you'}</StateChip></div>
      <p>I’d say no. Main then still runs every test, and pull requests get their results in about six minutes.</p>
      {answer ? <p className="quiet">Your answer: {answer}</p> : <div className="bar"><Button primary onClick={() => setAnswer('Only pull requests')}>Only pull requests</Button><Button onClick={() => setAnswer('Main too')}>Main too</Button></div>}
    </section>
  )
}

function Thread({ view, stopped, open }: { view: string; stopped: boolean; open: (id: string) => void }) {
  if (view === VIEWS[1]) return (
    <>
      <Said by="Faster test results"><p>Compare three tools that pick the tests for a change. We need one that works with Bazel.</p></Said>
      <Said by="Compare test tools"><p>Two of the three work with Bazel. I’m trying both on the last 50 changes.</p></Said>
    </>
  )
  return (
    <>
      <Said by="You"><p>The tests take too long. I want results within ten minutes.</p></Said>
      <Said by="Agent">
        <details><summary>Read 14 test reports and started an audit</summary><p className="quiet">afakt__tasks_create · Audit of slow tests · 2 s</p></details>
        <p>Half of all runs take over 14 minutes today. I wrote that down as a goal with three parts.</p>
        <Card id="goal" open={open} />
      </Said>
      <Said by="You"><p>Good. Start with whatever helps most.</p></Said>
      <Said by="Agent">
        <details><summary>Got 3 updates from afakt</summary><p className="quiet">Pull request #412 merged · Audit of slow tests ended · A build started</p></details>
        <p>The first part is done, and runs are down to 11 minutes. The second one needs a decision from you.</p>
        <Card id="report" open={open} />
        <Question />
      </Said>
      {stopped
        ? <p className="notice"><StateChip state="Watch">Interrupted</StateChip> The agent stopped in the middle of its reply. Your next message continues from here.</p>
        : <p className="quiet bar" role="status"><span className="spinner" aria-hidden="true" />Working for 40 s · comparing the two tools</p>}
    </>
  )
}

// Any other conversation of the list is idle and short.
function Idle({ name }: { name: string }) {
  return (
    <div className="chat">
      <div className="thread">
        <Said by="You"><p>{name}</p></Said>
        <Said by="Agent"><p>Here’s what I found. Tell me if you want me to go on.</p></Said>
        <p className="quiet">Idle. Your next message continues with the same files and history.</p>
      </div>
      <div className="foot"><Composer to={name} /></div>
    </div>
  )
}

function Chat({ start, stopped, open }: { start: string; stopped: boolean; open: (id: string) => void }) {
  const [view, setView] = useState(start)
  const task = view === VIEWS[2]
  const thread = useRef<HTMLDivElement>(null)
  // A chat opens at its newest message.
  useLayoutEffect(() => { thread.current!.scrollTop = thread.current!.scrollHeight }, [view])
  return (
    <div className="chat">
      <div className="thread" ref={thread}>{task ? <LogViewer lines={LOG} initialFollow /> : <Thread view={view} stopped={stopped} open={open} />}</div>
      <div className="foot">
        {task ? <p className="quiet">A task takes no messages. Its result goes to Faster test results.</p> : <Composer key={view} to={view === VIEWS[0] ? 'Faster test results' : view} busy={!stopped} />}
        <div className="switcher" role="group" aria-label="Show">
          {VIEWS.map((v, i) => <button type="button" key={v} aria-pressed={v === view} onClick={() => setView(v)}>{v}<span className="quiet">{['', 'Conversation · working', 'Task · ended'][i]}</span></button>)}
        </div>
      </div>
    </div>
  )
}

function Work({ open }: { open: (id: string) => void }) {
  return (
    <div className="work">
      <dl className="sums">{[['Test runs, median', '11 min'], ['Goal', '10 min'], ['Parts done', '1 of 3'], ['Needs you', '1']].map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
      {LINKED.filter((l) => l.kind === 'Work items' || l.kind === 'Builds').map((l) => <Card key={l.id} id={l.id} open={open} />)}
    </div>
  )
}

function Race() {
  return (
    <div className="race">
      <div className="lane quiet"><span />{STAGES.map((s) => <span key={s}>{s}</span>)}</div>
      {RACE.map(([name, at, state]) => (
        <div className="lane" key={name}><span><strong>{name}</strong><br /><span className="quiet">{state}</span></span>{STAGES.map((s, i) => <span key={s} className="step" data-past={i <= at || undefined}>{i === at && <span role="img" aria-label={`Here: ${s}`}>🐌</span>}</span>)}</div>
      ))}
    </div>
  )
}

function Panel({ shown, open }: { shown: string; open: (id: string) => void }) {
  const item = LINKED.find((l) => l.id === shown)
  if (item) return (
    <div className="linked">
      <div><Button onClick={() => open('')}>Back</Button></div>
      <span className="quiet">{item.kind.replace(/s$/, '')}</span>
      <h2>{item.title}</h2>
      <div><StateChip state={item.mark}>{item.state}</StateChip></div>
      <p>{item.text}</p>
      <dl className="facts">{item.facts.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>
      <a href="#workspace">Open full page</a>
    </div>
  )
  return (
    <div className="linked">
      <h2>Linked</h2>
      {[...new Set(LINKED.map((l) => l.kind))].map((kind) => (
        <section key={kind}><h3>{kind}</h3>{LINKED.filter((l) => l.kind === kind).map((l) => (
          <button type="button" className="link" key={l.id} onClick={() => open(l.id)}><span>{l.title}</span><StateChip state={l.mark}>{l.state}</StateChip></button>
        ))}</section>
      ))}
    </div>
  )
}

function Conversations({ current, loading, pick }: { current: string; loading: boolean; pick: (name: string) => void }) {
  return (
    <nav className="list" aria-label="Conversations">
      <Button primary onClick={() => pick('')}>New conversation</Button>
      {loading ? <Loading what="the conversations" /> : LIST.map(([group, items]) => (
        <section key={group}><h2>{group}</h2>{items.map(([name, , note]) => (
          <button type="button" key={name} aria-current={name === current ? 'page' : undefined} onClick={() => pick(name)}><span>{name}</span><span className="quiet">{note}</span></button>
        ))}</section>
      ))}
    </nav>
  )
}

export default function ConversationsScreen() {
  const state = new URLSearchParams(window.location.search).get('state')
  const [current, setCurrent] = useState(state === 'new' ? '' : 'Faster test results')
  const [list, setList] = useState(state === 'list' || !window.matchMedia('(max-width: 66rem)').matches)
  const [shown, setShown] = useState(state === 'record' ? 'build' : '')
  const [panel, setPanel] = useState(state === 'record' || !window.matchMedia('(max-width: 82rem)').matches)
  const open = (id: string) => { setShown(id); setPanel(true) }
  const loading = state === 'loading'
  const start = state === 'task' ? VIEWS[2] : state === 'sub' ? VIEWS[1] : VIEWS[0]
  return (
    <AppShell>
      <AppShellHeader><AppShellPanelButton panel="left" label="Navigation" /><strong>afakt</strong><span className="grow" /><AppShellPanelButton panel="right" label="Linked" /></AppShellHeader>
      <AppShellLeftPanel label="Navigation" defaultOpen={!window.matchMedia('(max-width: 96rem)').matches}>
        <div className="nav">{['Conversations', 'Server', 'Workers', 'LLM profiles'].map((n, i) => <a key={n} href="#workspace" aria-current={i ? undefined : 'page'}>{n}</a>)}</div>
      </AppShellLeftPanel>
      <AppShellContent>
        <div className="conversations" data-list={list || undefined}>
          {list && <Conversations current={current} loading={loading} pick={(name) => { setCurrent(name); if (window.matchMedia('(max-width: 42rem)').matches) setList(false) }} />}
          <div className="main">
            <div className="bar title"><Button aria-expanded={list} onClick={() => setList(!list)}>{list ? 'Hide list' : 'Conversations'}</Button><h1>{current || 'New conversation'}</h1></div>
            {loading ? <div className="thread"><Loading what="the messages" /></div> : current && current !== 'Faster test results' ? <Idle key={current} name={current} /> : current
              ? <Tabs key={current} label="Views" defaultValue={state === 'work' ? 'Work' : state === 'race' ? 'Race' : 'Chat'} items={{ Chat: <Chat start={start} stopped={state === 'interrupted'} open={open} />, Work: <Work open={open} />, Race: <Race /> }} />
              : <div className="new"><h2>What do you want to do?</h2><p className="quiet">Ask something, plan work, or start a project. The conversation can start tasks and other conversations for you.</p><Composer first /></div>}
          </div>
        </div>
      </AppShellContent>
      {current === 'Faster test results' && <AppShellRightPanel label="Linked" open={panel} onOpenChange={setPanel}>{loading ? <Loading what="the linked records" /> : <Panel shown={shown} open={setShown} />}</AppShellRightPanel>}
    </AppShell>
  )
}
