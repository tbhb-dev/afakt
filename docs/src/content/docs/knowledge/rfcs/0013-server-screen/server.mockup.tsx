// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The Server screen with invented data, in each state of its experience page.
import { AppShell, AppShellContent, AppShellHeader, AppShellLeftPanel, AppShellPanelButton } from '@afakt/ui/AppShell'
import { Button } from '@afakt/ui/Button'
import { CodeBlock } from '@afakt/ui/CodeBlock'
import { Link } from '@afakt/ui/Link'
import { PageHeader } from '@afakt/ui/PageHeader'
import { StateChip } from '@afakt/ui/StateChip'
import { StructuredList } from '@afakt/ui/StructuredList'
import { Time } from '@afakt/ui/Time'
import '@afakt/ui/styles.css'
import type { ReactNode } from 'react'
import './server.mockup.css'

const NOW = '2026-01-15T18:12:00Z'
const EARLIER = '2026-01-15T18:05:00Z'
const CHECKS = [
  { id: 'postgresql', words: 'PostgreSQL', means: 'The server can’t read or save its records, and may stop soon.' },
  { id: 'temporal', words: 'Temporal', means: 'No agent launch can start, and nobody can read a result.' },
  { id: 'nats', words: 'NATS', means: 'The server has lost its message bus.' },
  { id: 'socket', words: 'Socket for commands', means: 'Commands can’t get to the server.' },
  { id: 'model_socket', words: 'Socket for workloads and workers', means: 'New connections for model requests and repository downloads fail.' },
]

// Stand-ins for two parts that the design system lacks. A spinner turns while a refresh takes long.
function Spinner() {
  return (
    <>
      <span className="spinner" aria-hidden="true" />
      <span className="still">Refreshing</span>
    </>
  )
}

type PageProps = {
  line: ReactNode
  asOf?: string
  version?: string | null
  versionFrom?: string
  refreshing?: boolean
  children?: ReactNode
}

function Page({ line, asOf, version = '0.4.0', versionFrom, refreshing = false, children }: PageProps) {
  // Beside the button, so the button keeps its width, its place and the focus.
  const action = (
    <span className="refresh">
      {refreshing && <Spinner />}
      <Button>Refresh</Button>
    </span>
  )
  return (
    <AppShell>
      <AppShellHeader>
        <AppShellPanelButton panel="left" label="Navigation" />
        <strong>afakt</strong>
      </AppShellHeader>
      <AppShellLeftPanel label="Navigation">
        <nav aria-label="Main" className="nav">
          <a href="#workspace" aria-current="page">Server</a>
          <a href="#workspace">Workers</a>
          <a href="#workspace">LLM profiles</a>
        </nav>
      </AppShellLeftPanel>
      <AppShellContent>
        <div className="screen">
          <div>
            <PageHeader title="Server" action={action} asOf={asOf}>{line}</PageHeader>
            {/* Which server this is, in view at any window size. A person may have more than one. */}
            <p className="quiet">
              http://afakt.localhost{version && ` · version ${version}`}
              {versionFrom && <>, from <Time iso={versionFrom} /></>}
            </p>
          </div>
          {children}
        </div>
      </AppShellContent>
    </AppShell>
  )
}

// A failed check gets an outline, a mark and a word. Red and amber are only for alarms.
function Fault() {
  return (
    <section className="fault" aria-labelledby="fault">
      <div className="heading">
        <h2 id="fault">Temporal</h2>
        <StateChip state="Watch">Fails</StateChip>
      </div>
      <p>No agent launch can start, and nobody can read a result. <Link href="#workspace">See what to do</Link>.</p>
    </section>
  )
}

// With no new answer, the results are history: a dashed outline, the word Unknown and their time.
function Checks({ failed = [], stale = false, busy = false }: { failed?: string[]; stale?: boolean; busy?: boolean }) {
  return (
    <section className={stale ? 'group old' : 'group'} aria-labelledby="checks" aria-busy={busy || undefined}>
      <div className="heading">
        <h2 id="checks">Checks</h2>
        {stale && <StateChip state="Unknown" />}
      </div>
      {stale && <p>Last results, from <Time iso={EARLIER} /></p>}
      <StructuredList
        label="Checks"
        items={CHECKS.filter((c) => !failed.includes(c.id)).map((c) => ({
          id: c.id,
          label: c.words,
          value: <span className="quiet">{stale ? 'Passed' : 'Passes'}</span>,
        }))}
      />
    </section>
  )
}

// Before the first answer, shapes hold the place of the checks. They claim no number and no result.
function ContentSkeleton() {
  return (
    <section className="group" aria-labelledby="checks" aria-busy="true">
      <h2 id="checks">Checks</h2>
      <div className="skeleton" aria-hidden="true">
        <span />
        <span />
        <span />
      </div>
    </section>
  )
}

// What needs a person somewhere else on this server. With nothing to say, there's no line.
function Elsewhere() {
  return (
    <ul className="elsewhere">
      <li><Link href="#workspace">1 of 3 workers needs you</Link></li>
      <li><Link href="#workspace">1 of 4 LLM profiles needs you</Link></li>
    </ul>
  )
}

export default function Server() {
  const state = new URLSearchParams(window.location.search).get('state')
  if (state === 'loading') return (
    <Page line="Asking the server" version={null}>
      <ContentSkeleton />
    </Page>
  )
  if (state === 'refreshing') return (
    <Page line="5 of 5 checks pass" asOf={NOW} refreshing>
      <Checks busy />
    </Page>
  )
  if (state === 'error') return (
    <Page line="The server doesn’t answer" version={null}>
      <p>Start it on its own computer:</p>
      <CodeBlock code="afakt server start" language="shellscript" />
    </Page>
  )
  if (state === 'failed') return (
    <Page line="1 of 5 checks fails" asOf={NOW}>
      <Fault />
      <Checks failed={['temporal']} />
    </Page>
  )
  if (state === 'elsewhere') return (
    <Page line="5 of 5 checks pass" asOf={NOW}>
      <Elsewhere />
      <Checks />
    </Page>
  )
  if (state === 'empty') return (
    <Page line="The server answers" asOf={NOW}>
      <p>It has no checks.</p>
    </Page>
  )
  if (state === 'half') return (
    <Page line="5 of 5 checks pass" asOf={NOW} version="unknown">
      <Checks />
    </Page>
  )
  if (state === 'stale') return (
    <Page line={<>No answer since <Time iso={EARLIER} /></>} versionFrom={EARLIER}>
      <Checks stale />
    </Page>
  )
  return (
    <Page line="5 of 5 checks pass" asOf={NOW}>
      <Checks />
    </Page>
  )
}
