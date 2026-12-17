import { RecordText } from '../../../_lib/record-text'
import { stateStory } from '../../../_lib/screen-state'
import React from 'react'
import { Time } from '../../../_lib/time'
import { sample } from '../../../_lib/fixtures/times'
import { base, head } from '../../../_lib/fixtures/detail'
import { reports } from '../../../_lib/fixtures/sb-c11-factory-screens'
import { StatusChip } from '../../../components/status-chip'
import { Frame, Count, pr, story, useSelection, type Props } from './evidence'

function Percentage({ value, target }: { value: number; target: number }) {
  return (
    <div className="scale" aria-hidden>
      <svg viewBox="0 0 320 32" width="100%">
        <path stroke="currentColor" d="M10 20H310" />
        <path stroke="currentColor" strokeWidth="2" d={'M' + (10 + 3 * target) + ' 12v16'} />
        <path fill="currentColor" d={'M' + (10 + 3 * value) + ' 18l-6 -10h12Z'} />
      </svg>
      <div className="row context">
        <RecordText>0%</RecordText> <span className="push">Target <RecordText>{target}</RecordText>%</span><RecordText>100%</RecordText>
      </div>
    </div>
  )
}
function QualityReports({ scenario }: Props) {
  const busy = scenario === 'busy'
  const { index, select, back } = useSelection()
  const [name, failure, pass] = reports[index]
  const check = pr + 'checks'
  return (
    <Frame name="Quality reports" scenario={scenario} empty="No reports configured" url={check}>
      <p>
        Tested <code>{head}</code> <RecordText>· Attempt 1 · Board workspace · Observed</RecordText> <Time iso={sample.reviewed} />
      </p>
      <div className="columns">
        <div>
          {reports.slice(0, busy ? 6 : 3).map(([label], i) => {
            const failed = busy && i !== 2
            const value = i === 1 ? (busy ? 82 : 88) : busy ? 90 : 95
            const target = i === 1 ? 85 : 90
            const count = Number(failed)
            return (
              <section key={label}>
                <button
                  id={'item-' + i}
                  className="pick"
                  aria-current={index === i}
                  onClick={() => select(i)}
                >
                  <span className="row">
                    <strong>{label}</strong>
                    <span className="push">
                      {failed ? <StatusChip state="Watch">Watch · Gate failed</StatusChip> : 'Gate passed'}
                    </span>
                  </span>
                  {i === 1 || i === 2 ? (
                    <>
                      <span className="entry">
                        <Count
                          label={i === 1 ? 'Lines covered' : 'Mutations caught'}
                          n={i === 1 ? value : value * 0.4}
                        />{' '}
                        <Count label="of" n={i === 1 ? 100 : 40} /> <RecordText>{value + '% · At least ' + target + '% required'}</RecordText>
                      </span>
                      {i === 1 && (
                        <span className="context">
                          <RecordText>{busy ? 'Down 4' : 'Up 2'}</RecordText> <RecordText>percentage points from 86% at</RecordText> <RecordText>{base}</RecordText>
                        </span>
                      )}
                      <Percentage value={value} target={target} />
                    </>
                  ) : (
                    <span className="entry">
                      {!i && <Count label="Passed" n={38 - count} />}
                      <Count
                        label={
                          [
                            'Required failures',
                            '',
                            '',
                            'New errors',
                            'New high or critical findings',
                            'Open blockers',
                          ][i]
                        }
                        n={count}
                      />
                      {!i && <Count label="Skipped" n={0} />}
                      <Count label="Must equal" n={0} />
                      <Count label="Over limit" n={count} />
                    </span>
                  )}
                </button>
              </section>
            )
          })}
        </div>
        <aside>
          <section aria-live="polite">
            <h2 id="evidence-title" tabIndex={-1}>
              {name} evidence
            </h2>
            <code>{head}</code> <RecordText>· Attempt 1</RecordText><p><RecordText>{busy ? failure : pass}</RecordText></p>
            <a
              href={
                index === 0
                  ? story('checks-and-logs', scenario)
                  : index === 5
                    ? pr + 'files#discussion_r1827318'
                    : index === 4
                      ? check
                      : story('diff-viewer', scenario) +
                        '#file-' +
                        (busy && (index === 2 || index === 3) ? 1 : 0)
              }
            >
              {index === 0
                ? 'View test log'
                : index === 5
                  ? 'Open review thread'
                  : index === 4
                    ? 'Open source check'
                    : 'Inspect file'}
            </a>
            <p>Detailed report available only in Factory.</p>
            {back}
          </section>
        </aside>
      </div>
    </Frame>
  )
}
export default {
  title: 'Experiences/Factory/Screens/Quality reports',
  component: QualityReports,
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
