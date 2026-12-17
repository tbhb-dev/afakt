import { RecordText } from '../_lib/record-text'
import React from 'react'
import { useState } from 'react'
import { Screen, Count, Stamp, Sheet, Work } from './interaction-patterns'
import { tasks } from '../_lib/fixtures/sb-c08-patterns'
import { Button } from '../components/button'
import { StatusChip } from '../components/status-chip'
export default {
  title: 'Patterns/Cycles',
  parameters: { layout: 'fullscreen' },
}
function Cycle({
  stage = 'Upcoming',
  picker = false,
  changed = false,
  backlog = false,
}) {
  const [places, set] = useState([
      stage === 'Closed' ? (backlog ? 'Backlog' : 'Spring') : 'Winter',
      changed ? 'Spring' : 'Winter',
      changed ? 'Winter' : 'Backlog',
      'Spring',
    ]),
    [phase, step] = useState(stage),
    [selected, pick] = useState(picker ? 0 : -1),
    [destination, choose] = useState('Spring'),
    [log, record] = useState<string[]>(
      changed
        ? [
            tasks[1].title + ' · Removed from Winter · Added to Spring',
            tasks[2].title + ' · Added to Winter',
          ]
        : stage === 'Closed'
          ? [tasks[0].title + ' · Moved from Winter to ' + places[0]]
          : [],
    ),
    [plan, snapshot] = useState<string[]>(
      tasks.slice(0, 2).map((t) => t.title),
    ),
    [done, complete] = useState<number[]>(
      ['Closing', 'Closed'].includes(stage) ? [1] : [],
    )
  function load(name: string) {
    return tasks.reduce(
      (sum, t, i) => sum + (places[i] === name ? t.points : 0),
      0,
    )
  }
  const closing = phase === 'Closing',
    closed = phase === 'Closed'
  return (
    <Screen title="Flight controls · Cycles" scope="Issues">
      <p>
        Winter · <Stamp date /> – <Stamp date m={10080} /> · {phase}
      </p>
      <div className="pairing">
        {['Winter', 'Spring'].map((name) => (
          <section key={name} className="cell">
            <h2>{name}</h2>
            {name === 'Spring' && (
              <p>
                <Stamp date m={10080} /> – <Stamp date m={20160} />
              </p>
            )}
            <div className="row">
              <Count label="Points" n={load(name)} />
              <Count label="Capacity" n={10} />
            </div>
            <progress
              aria-label={name + ' points'}
              max={10}
              value={load(name)}
            />
          </section>
        ))}
      </div>
      <p>Missing estimate · Collect drift traces ({places[2]})</p>
      {phase === 'Upcoming' && (
        <Button
          primary
          onClick={() => {
            snapshot(
              tasks
                .filter((_, i) => places[i] === 'Winter')
                .map((t) => t.title),
            )
            step('Active')
          }}
        >
          Start winter cycle
        </Button>
      )}
      {phase === 'Active' && (
        <Button onClick={() => step('Closing')}>Review close</Button>
      )}
      {closing && (
        <>
          <StatusChip state="Watch">Watch · Move unfinished work</StatusChip>
          <Button
            disabled={places.some(
              (p, i) => p === 'Winter' && !done.includes(i),
            )}
            onClick={() => step('Closed')}
          >
            Close winter cycle
          </Button>
        </>
      )}
      {phase !== 'Upcoming' && (
        <p><RecordText>Planned at start · {plan.join(', ') || 'No issues'}</RecordText></p>
      )}
      <div role="status"><RecordText>{log.at(-1)}</RecordText></div>
      <div className="pairing">
        {['Winter', 'Backlog', 'Spring'].map((name) => (
          <section className="stack" key={name}>
            <h2>{name}</h2>
            {tasks.map(
              (t, i) =>
                places[i] === name && (
                  <div className="cell" id={'task' + i} key={t.title}>
                    <strong>{t.title}</strong>
                    <p>
                      <RecordText>{done.includes(i) ? 'Completed' : 'Unfinished'} ·{' '}
                      {t.points ? t.points + ' points' : 'Unestimated'}</RecordText>
                    </p>
                    {i === 0 && (
                      <small>Factory · Trace reconnect still running</small>
                    )}
                    {!done.includes(i) && (
                      <>
                        <Button
                          aria-label={'Move to cycle · ' + t.title}
                          onClick={() => {
                            pick(i)
                            choose(name === 'Spring' ? 'Backlog' : 'Spring')
                          }}
                        >
                          Move to cycle
                        </Button>
                        {phase === 'Active' && name === 'Winter' && (
                          <Button onClick={() => complete([...done, i])}>
                            Mark complete
                          </Button>
                        )}
                      </>
                    )}
                  </div>
                ),
            )}
          </section>
        ))}
      </div>
      <h2>Scope history</h2>
      {log.map((line, i) => (
        <a
          key={i}
          href={'#task' + tasks.findIndex((t) => line.startsWith(t.title))}
        >
          <RecordText>{line}</RecordText>
        </a>
      ))}
      <h2>Session proposal</h2>
      <p>Move checkpoint replay to Spring. The current execution continues.</p>
      <Work panel />
      {selected >= 0 && (
        <Sheet title={'Move ' + tasks[selected].title} close={() => pick(-1)}>
          <label>
            Destination{' '}
            <span className="reticle">
              <select
                value={destination}
                onChange={(e) => choose(e.target.value)}
              >
                {['Winter', 'Spring', 'Backlog']
                  .filter(
                    (n) =>
                      n !== places[selected] &&
                      !(n === 'Winter' && (closing || closed)),
                  )
                  .map((n) => (
                    <option key={n}>{n}</option>
                  ))}
              </select>
            </span>
          </label>
          {destination !== 'Backlog' && (
            <p>
              <RecordText>Projected load · {load(destination) + tasks[selected].points} / 10
              points</RecordText>
            </p>
          )}
          <Button
            primary
            onClick={() => {
              record([
                ...log,
                tasks[selected].title +
                  ' · Removed from ' +
                  places[selected] +
                  ' · Added to ' +
                  destination +
                  (destination === 'Backlog'
                    ? ''
                    : ' · ' +
                      (load(destination) + tasks[selected].points) +
                      ' / 10 points'),
              ])
              set(places.map((p, i) => (i === selected ? destination : p)))
              pick(-1)
            }}
          >
            Confirm move
          </Button>
        </Sheet>
      )}
    </Screen>
  )
}

export const WinterCycle = () => <Cycle />
export const MovePicker = () => <Cycle picker />
export const ActivePlan = () => <Cycle stage="Active" />
export const ScopeChanges = () => <Cycle stage="Active" changed />
export const ClosingReview = () => <Cycle stage="Closing" />
export const CarryForward = () => <Cycle stage="Closing" picker />
export const ClosedSnapshot = () => <Cycle stage="Closed" />
export const ReturnedToBacklog = () => <Cycle stage="Closed" backlog />
