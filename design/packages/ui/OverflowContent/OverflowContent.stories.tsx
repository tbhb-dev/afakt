import React, { useState } from 'react'
import { Screen, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { Time } from '../Time/Time'
import { SbC10PatternsRecords as records, SbC10PatternsAt as at, SbC10PatternsPath as path, SbC10PatternsRevision as revision } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  tags: ['draft'],
  title: 'Patterns/Overflow content',
  parameters: { layout: 'fullscreen' },
}
function Evidence({
  initialLog = false,
  initialFocus = false,
  initialFull = false,
  initialPanel = '',
}) {
  const [full, toggle] = useState(initialFull),
    [panel, show] = useState(initialPanel),
    [result, say] = useState('')
  return (
    <Screen title="Replay the full transatlantic route after reconnecting to the standby receiver">
      <Work record={records[1]} />
      <section className="cell">
        <h2>Revision under approval</h2>
        <code>{revision}</code>
        <code>
          <span aria-hidden>
            {full ? path : 'flight/…/polar-route-recording.json'}
          </span>
          <span className="reply-announcement">{path}</span>
        </code>
        <div className="row">
          <Button aria-expanded={full} onClick={() => toggle(!full)}>
            {full ? 'Shorten path' : 'Show full path'}
          </Button>
          <Button
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(path)
                say('Full path copied')
              } catch {
                toggle(true)
                say('Select the full path to copy it')
              }
            }}
          >
            Copy path
          </Button>
        </div>
        <details open={initialLog}>
          <summary>Receiver log</summary>
          {[
            'Connected to standby',
            'Loaded checkpoint',
            'Rejected packet · Sequence number precedes the last confirmed position',
            'Retry stopped · Missing route signature',
          ].map((s, i) => (
            <p key={s}>
              <Time iso={at(i)} /> · {s}
            </p>
          ))}
        </details>
        <pre
          ref={initialFocus ? (el) => { el?.focus() } : undefined}
          tabIndex={0}
          aria-label="Route diff"
          style={{ whiteSpace: 'pre-wrap', overflowX: 'auto' }}
        >
          {'+ replay.fromCheckpoint("' + path + '")'}
        </pre>
        <div className="row">
          <Button primary onClick={() => show('Factory detail')}>
            Inspect failed replay
          </Button>
          <Button aria-expanded={panel === 'More'} onClick={() => show('More')}>
            More · Polar route replay
          </Button>
        </div>
        <div role="status">{result}</div>
      </section>
      {panel && (
        <Sheet title={panel} close={() => show('')}>
          {panel === 'More' ? (
            ['Save trace for offline review', 'Pin replay to the session'].map(
              (x) => (
                <Button
                  key={x}
                  onClick={() => {
                    say(x + ' · Done')
                    show('')
                  }}
                >
                  {x}
                </Button>
              ),
            )
          ) : (
            <Work record={records[2]} />
          )}
        </Sheet>
      )}
    </Screen>
  )
}

export const ReplayEvidence = () => <Evidence />
export const FullPath = () => <Evidence initialFull />
export const ExpandedLog = () => <Evidence initialLog />
export const MoreActions = () => <Evidence initialPanel="More" />
export const CompleteRecord = () => <Evidence initialPanel="Factory detail" />
export const KeyboardDiff = () => <Evidence initialFocus initialFull />
