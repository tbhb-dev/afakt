// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The LLM profiles screen with invented data, in each state of its experience page.
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton } from '@afakt/ui/AppShell'
import { Button } from '@afakt/ui/Button'
import { CodeBlock } from '@afakt/ui/CodeBlock'
import { StateChip } from '@afakt/ui/StateChip'
import { Time } from '@afakt/ui/Time'
import '@afakt/ui/styles.css'
import type { ReactNode } from 'react'
import './llm-profiles.mockup.css'

type Profile = { key: string; provider: string; name: string; state: string; why?: string; secret: string; created: string; changed: string }

const NOW = '2026-01-15T18:12:00Z'
const PROFILES: Profile[] = [
  { key: 'claude-code-overnight', provider: 'Claude Code', name: 'overnight', state: 'Not loaded yet', secret: 'claude-second', created: '2026-01-14T01:05:00Z', changed: '2026-01-14T01:05:00Z' },
  { key: 'anthropic-api-trials', provider: 'Anthropic API', name: 'trials', state: 'Not loaded yet', secret: 'anthropic-key', created: '2026-01-09T14:41:00Z', changed: '2026-01-11T09:12:00Z' },
  { key: 'codex-primary', provider: 'Codex', name: 'primary', state: 'Needs a new secret', why: 'The secret no longer works.', secret: 'codex-login', created: '2026-01-06T15:20:00Z', changed: '2026-01-06T15:20:00Z' },
  { key: 'claude-code-primary', provider: 'Claude Code', name: 'primary', state: 'Ready', secret: 'claude', created: '2026-01-05T20:30:00Z', changed: '2026-01-05T20:30:00Z' },
]

function Row({ profile: p }: { profile: Profile }) {
  return (
    <li>
      <details>
        <summary className="row">
          <span className="mark" aria-hidden>›</span>
          <span>{p.provider}</span>
          <strong>{p.name}</strong>
          <span className="quiet">{p.state}</span>
        </summary>
        <dl className="facts">
          <dt>Secret</dt><dd>{p.secret}</dd>
          <dt>Created</dt><dd><Time iso={p.created} date /></dd>
          <dt>Changed</dt><dd>{p.changed === p.created ? 'Never' : <Time iso={p.changed} date />}</dd>
        </dl>
      </details>
    </li>
  )
}

// A profile that needs a person, above the list.
function Box({ profile: p }: { profile: Profile }) {
  return (
    <section className="box">
      <div className="head"><h2>{p.provider} · {p.name}</h2><StateChip state="Decision">{p.state}</StateChip></div>
      <p>{p.why} Sign in again on the server’s computer:</p>
      <CodeBlock code={`afakt secret rotate ${p.secret}`} />
    </section>
  )
}

function Page({ line, asOf = true, children }: { line: ReactNode; asOf?: boolean; children?: ReactNode }) {
  return (
    <AppShell>
      <AppShellHeader>
        <AppShellPanelButton panel="left" label="Navigation" />
        <strong>afakt</strong>
      </AppShellHeader>
      <AppShellLeftPanel label="Navigation">
        <nav aria-label="Main" className="nav">
          <a href="#workspace">Server</a>
          <a href="#workspace" aria-current="page">LLM profiles</a>
        </nav>
      </AppShellLeftPanel>
      <AppShellContent>
        <div className="screen">
          <div className="head">
            <h1>LLM profiles</h1>
            <Button>Refresh</Button>
          </div>
          <p>{line}{asOf && <span className="quiet"> · as of <Time iso={NOW} /></span>}</p>
          {children}
        </div>
      </AppShellContent>
    </AppShell>
  )
}

function Lists({ profiles }: { profiles: Profile[] }) {
  return (
    <>
      {profiles.filter((p) => p.why).map((p) => <Box key={p.key} profile={p} />)}
      <ul className="list">{profiles.filter((p) => !p.why).map((p) => <Row key={p.key} profile={p} />)}</ul>
    </>
  )
}

export default function LlmProfiles() {
  const state = new URLSearchParams(window.location.search).get('state')
  if (state === 'loading') return <Page line="Asking the server" asOf={false} />
  if (state === 'error') return (
    <Page line="The server didn’t send its profiles" asOf={false}>
      <p>Look at the <a href="#workspace">server</a>. Request 7f3a9c21.</p>
    </Page>
  )
  if (state === 'empty') return (
    <Page line="No LLM profiles yet">
      <p>An agent needs one to use a model. Create the first one on the server’s computer:</p>
      <CodeBlock code="afakt llm profile create claude-code primary" />
    </Page>
  )
  if (state === 'quiet') return (
    <Page line="4 profiles">
      <Lists profiles={PROFILES.map((p) => ({ ...p, state: 'Not loaded yet', why: undefined }))} />
    </Page>
  )
  return (
    <Page line={state === 'stale' ? <>No answer since <Time iso={NOW} /></> : '1 of 4 profiles needs you'} asOf={state !== 'stale'}>
      <Lists profiles={state === 'stale' ? PROFILES.map((p) => (p.state === 'Ready' ? { ...p, state: '' } : p)) : PROFILES} />
    </Page>
  )
}
