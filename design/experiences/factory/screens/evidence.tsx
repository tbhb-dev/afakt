import React, { useState } from 'react'
import { ScreenShell } from '../../../_lib/screen-state'
import { Time } from '../../../_lib/time'
import { sample } from '../../../_lib/fixtures/times'
import { base, head, title, longTitle } from '../../../_lib/fixtures/detail'
import { files } from '../../../_lib/fixtures/sb-c11-factory-screens'
import { Button } from '../../../components/button'
import '../../../_lib/disabled.css'
import '../../planning/screens/issue-detail.css'
import './evidence.css'

export type Props = { scenario: 'typical' | 'busy' | 'empty' }
export const pr = 'https://example.org/demo/sky-route/pull/418/'
export function story(screen: string, scenario: string) {
  return '?viewMode=story&id=experiences-factory-screens-' + screen + '--' + scenario
}
export function Frame({
  scenario,
  name,
  url,
  empty,
  children,
  pair,
}: Props & {
  pair?: string
  name: string
  url: string
  empty: string
  children: React.ReactNode
}) {
  return (
    <ScreenShell defaultCurrent="Pull requests" showHeading={false}>
      <article className="record factory-evidence">
        <div className="row context">
          <code>Factory / sky-route / Pull requests / #418</code>
          <span className="push">
            Updated <Time iso={sample.reviewed} />
          </span>
        </div>
        <h1>{name}</h1>
        <p>
          <a href={story('pr-detail', scenario === 'empty' ? 'early' : scenario)}>
            {scenario === 'busy' ? longTitle : title}
          </a>
        </p>
        <div className="row">
          <code>
            fix/restore-board · {pair ?? 'Base ' + (scenario === 'empty' ? head : base) + ' → Head ' + head}
          </code>
          <Button asChild className="push">
            <a href={url}>Open on GitHub</a>
          </Button>
        </div>
        {scenario === 'empty' ? (
          <section>
            <h2>{empty}</h2>
          </section>
        ) : (
          children
        )}
      </article>
    </ScreenShell>
  )
}
export function Count({ label, n }: { label: string; n: number }) {
  return (
    <span className="context">
      {label}{' '}
      <code className="quantity" data-zero={!n}>
        {n}
      </code>
    </span>
  )
}
export function focus(id: string) {
  requestAnimationFrame(() => document.getElementById(id)?.focus())
}
export function useSelection() {
  const [index, set] = useState(0)
  return {
    index,
    select(i: number) {
      set(i)
      focus('evidence-title')
    },
    back: <Button onClick={() => focus('item-' + index)}>Back</Button>,
  }
}
export function changes(busy: boolean) {
  return files.slice(0, busy ? files.length : 1).map((file, index) => {
    const hunks = busy ? file.hunks : file.hunks.slice(0, 1)
    return {
      ...file,
      index,
      hunks,
      added: hunks.reduce((n, h) => n + h.length - 3, 0),
      deleted: hunks.length,
    }
  })
}
