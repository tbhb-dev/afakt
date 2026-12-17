import { RecordText } from '../../../_lib/record-text'
import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Time } from '../../../_lib/time'
import { checks, head, commits } from '../../../_lib/fixtures/detail'
import { runs, previousRun } from '../../../_lib/fixtures/sb-c11-factory-screens'
import { RunLog } from '../../screens/run-log'
import { checkLines } from '../../../_lib/fixtures/sb-c41-logs-in-screens'
import { Button } from '../../../components/button'
import { StatusChip } from '../../../components/status-chip'
import { Frame, pr, story, focus, useSelection, type Props } from './evidence'

function Log({ run, failed, job, sha }: { sha: string; run: string[]; failed: boolean; job: string }) {
  const [name] = run
  const lines = checkLines(run, sha, failed)
  const first = lines.findIndex(line => line.error)
  return (
    <section>
      <h2 tabIndex={-1} id="evidence-title">
        {name} · <RecordText>{sha}</RecordText> <RecordText>· Attempt 1</RecordText>
      </h2>
      <a href={job}>Open on GitHub</a>
      {first >= 0 && (
        <p>
          <a id="failure" href={'#L' + (first + 1)}>
            Run {name} · <Time iso={lines[first].iso} /> · Line <RecordText>{first + 1}</RecordText> · <RecordText>{lines[first].message}</RecordText>
          </a>
        </p>
      )}
      <RunLog lines={lines} failed={failed} />
      {failed && <Button onClick={() => focus('failure')}>Return to failures</Button>}
    </section>
  )
}
function Checks({ scenario }: Props) {
  const busy = scenario === 'busy'
  const rows = busy ? [...runs, previousRun] : checks.slice(0, 3)
  const { index, select, back } = useSelection()
  return (
    <Frame scenario={scenario} name="Checks and logs" empty="No checks configured" url={pr + 'checks'}>
      <p>
        <a href={story('commit-history', scenario)}>Commit history</a>
      </p>
      <div className="columns">
        <div>
          {rows.map(([name, start, duration], i) => (
            <section key={name + start}>
              {rows[i] === previousRun && <h2>Earlier head</h2>}
              <button id={'item-' + i} className="pick" aria-current={index === i} onClick={() => select(i)}>
                <span className="row">
                  <strong>{name}</strong>
                  <span className="push">
                    {busy && !i ? <StatusChip state="Watch">Failed</StatusChip> : 'Passed'}
                  </span>
                </span>
                <span className="entry context">
                  <RecordText>{'Required · ' + (rows[i] === previousRun ? 'Stale · ' + commits[1][0] : head) + ' · Attempt 1'}</RecordText>{' '}
                  <span>
                    Started <Time iso={start} />
                  </span>{' '}
                  <RecordText>{'Duration ' + duration}</RecordText>
                </span>
              </button>
            </section>
          ))}
        </div>
        <aside>
          <Log
            sha={rows[index] === previousRun ? commits[1][0] : head}
            key={index}
            run={rows[index]}
            failed={busy && !index}
            job={pr + 'checks?check_run_id=' + (83190271 + checks.indexOf(rows[index]))}
          />
          <section>{back}</section>
        </aside>
      </div>
    </Frame>
  )
}
export default {
  title: 'Experiences/Factory/Screens/Checks and logs',
  component: Checks,
  parameters: { layout: 'fullscreen' },
}

export const Typical = { args: { scenario: 'typical' } }
export const Busy = { args: { scenario: 'busy' } }
export const Phone = {
  ...Busy,
  globals: { viewport: { value: 'mobile1', isRotated: false } },
}
export const Empty = { args: { scenario: 'empty' } }

export const Loading = stateStory(Typical, 'Loading')
export const Error = stateStory(Typical, 'Error')
export const StaleData = stateStory(Typical, 'StaleData')
export const PermissionDenied = stateStory(Typical, 'PermissionDenied')
export const ReadOnly = stateStory(Typical, 'ReadOnly')
export const AlarmFlood = stateStory(Typical, 'AlarmFlood')
