import { RecordText } from '../../../_lib/record-text'
import { stateStory } from '../../../_lib/screen-state'
import React, { useState } from 'react'
import { changes, Count, Frame, pr, story, type Props } from './evidence'

function ChangeSummary({ scenario }: Props) {
  const [area, setArea] = useState('All areas')
  const files = changes(scenario === 'busy')
  const areas = [...new Set(files.map((f) => f.area))]
  const visible = files.filter((f) => area === 'All areas' || f.area === area)
  return (
    <Frame scenario={scenario} name="Change summary" empty="No changes" url={pr + 'files'}>
      <div className="columns">
        <div>
          <section>
            <div className="row">
              <Count label="Files" n={files.length} />
              <Count label="Areas" n={areas.length} />
              <Count label="Lines added" n={files.reduce((n, f) => n + f.added, 0)} />
              <Count label="Lines deleted" n={files.reduce((n, f) => n + f.deleted, 0)} />
            </div>
            <p className="row">
              <label>
                Area{' '}
                <select value={area} onChange={(e) => setArea(e.target.value)}>
                  {['All areas', ...areas].map((a) => (
                    <option key={a}>{a}</option>
                  ))}
                </select>
              </label>
              <span role="status">
                {area} · <Count label="Showing" n={visible.length} /> <Count label="of" n={files.length} />
              </span>
            </p>
          </section>
          {areas
            .filter((a) => area === 'All areas' || a === area)
            .map((a) => (
              <section key={a}>
                <h2>{a}</h2>
                {visible
                  .filter((f) => f.area === a)
                  .map((f) => (
                    <div className="entry" key={f.path}>
                      <a href={story('diff-viewer', scenario) + '#file-' + f.index}>
                        <code>{f.path}</code> · Modified
                      </a>
                      <span className="push">
                        <Count label="Added" n={f.added} /> <Count label="Deleted" n={f.deleted} />
                      </span>
                    </div>
                  ))}
                <p>{a === 'Boards' ? <>Risk · {files[0].risk}</> : 'Risk unknown'}</p>
              </section>
            ))}
        </div>
        <aside>
          <section>
            <h2>Review focus</h2>
            <p>Confirm the operator can still read the saved board before reopening it.</p>
            <a href={story('diff-viewer', scenario)}><RecordText>Inspect session.ts at line 44</RecordText></a>
          </section>
        </aside>
      </div>
    </Frame>
  )
}
export default {
  title: 'Experiences/Factory/Screens/Change summary',
  component: ChangeSummary,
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
