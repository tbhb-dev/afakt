import { RecordText } from '@afakt/ui'
import { stateStory } from '@afakt/fixtures'
import React, { useState } from 'react'
import { Time } from '@afakt/ui'
import { TimesSample as sample } from '@afakt/fixtures'
import { DetailBase as base } from '@afakt/fixtures'
import { SbC11FactoryScreensRevisions as revisions, SbC11FactoryScreensIds as ids, SbC11FactoryScreensFiles as files } from '@afakt/fixtures'
import { Button } from '@afakt/ui'
import { Frame, pr, story, useSelection, focus, type Props } from './evidence'

function CommitHistory({ scenario }: Props) {
  const busy = scenario === 'busy'
  const rows = revisions.slice(0, busy ? 5 : 2)
  const { index, select, back } = useSelection()
  const [message, setMessage] = useState('')
  const parent = rows[index + 1]?.[0] ?? base
  const id = ids[index]
  const file = files[index]
  return (
    <Frame name="Commit history" scenario={scenario} empty="No commits" url={pr + 'commits'}>
      <div className="columns">
        <div>
          {rows.map(([sha, subject, at], i) => (
            <section key={sha}>
              <button
                className="pick"
                aria-current={i === index}
                id={'item-' + i}
                onClick={() => {
                  setMessage('')
                  select(i)
                }}
              >
                <strong>{subject}</strong>
                <span className="entry">
                  <code>{sha}</code> <RecordText>{i === 0 ? 'Current head · Run 812' : 'Run 812'}</RecordText> <Time iso={at} />
                </span>
                {i === 0 && busy ? (
                  <RecordText>{'Awaiting review on ' + sha}</RecordText>
                ) : i < 2 ? (
                  <span className="context">
                    Accepted on <RecordText>{sha}</RecordText> · <RecordText>{i ? 'Sam Park' : 'Review agent 31'}</RecordText> <RecordText>· Attempt 1 ·</RecordText>{' '}
                    <Time iso={i ? sample.comment : sample.reviewed} />
                  </span>
                ) : (
                  'No verdict recorded'
                )}
              </button>
              {!i && (
                <p>
                  <a href={story('checks-and-logs', scenario)}>Checks for <RecordText>{sha}</RecordText></a>
                </p>
              )}
            </section>
          ))}
        </div>
        <aside>
          <section>
            <h2 id="evidence-title" tabIndex={-1}>
              {rows[index][1]}
            </h2>
            Full ID{' '}
            <p>
              <code>{id}</code>
            </p>
            <Button
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(id)
                  setMessage('Copied')
                } catch {
                  setMessage('Clipboard unavailable. Select the full ID above.')
                }
              }}
            >
              Copy full ID
            </Button>{' '}
            <span role="status"><RecordText>{message}</RecordText></span>
            <p>
              <a href={pr + 'commits/' + id}>Open on GitHub</a>
            </p>
          </section>
          <section>
            <h2>Change summary</h2>
            <p>
              {rows[index][1]} in <code>{file.path}</code>.
            </p>
            <a href={story('diff-viewer', scenario) + '#commit-' + index}><RecordText>Compare with parent 1 ·</RecordText> <RecordText>{parent}</RecordText></a>
          </section>
          <section className="row">
            {back}
            <Button onClick={() => focus('item-0')}>View current head</Button>
          </section>
        </aside>
      </div>
    </Frame>
  )
}
export default {
  title: 'Experiences/Factory/Screens/Commit history',
  component: CommitHistory,
  parameters: { layout: 'fullscreen' },
}

export const Typical = { args: { scenario: 'typical' } }
export const Busy = { args: { scenario: 'busy' } }
export const Empty = { args: { scenario: 'empty' } }

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')
