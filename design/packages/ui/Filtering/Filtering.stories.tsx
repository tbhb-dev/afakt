import { SbC31PatternStatesAReplayQueue as replayQueue } from '@afakt/fixtures'
import React from 'react'
import { useState, useRef } from 'react'
import { Screen, Work, Sheet, Count } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StateChip } from '../StateChip/StateChip'
import { SbC09PatternsRun as run, SbC09PatternsJobs as exampleJobs } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Filtering',
  parameters: { layout: 'fullscreen' },
}

function Queue({
  jobs = exampleJobs,
  initialHost = 'All',
  states = ['Queued', 'Running'],
  pending = false,
  failed = false,
  selection = '',
  focus = false,
}) {
  const [active, set] = useState(states),
    [draft, edit] = useState<string[] | null>(
      pending ? ['Running', 'Complete'] : null,
    ),
    [host, choose] = useState(initialHost),
    [saved, save] = useState({ active: ['Queued', 'Running'], host: 'All' }),
    [error, fail] = useState(failed),
    [selected, pick] = useState(selection)
  const trigger = useRef<HTMLButtonElement>(null)
  const rows = jobs.filter(
    ([, h, s]) =>
      (host === 'All' || h === host) && (!active.length || active.includes(s)),
  )
  const changed = host !== saved.host || active.join() != saved.active.join()
  function close() {
    edit(null)
    requestAnimationFrame(() => trigger.current?.focus())
  }
  return (
    <Screen title="Replay queue" counts={{ 'Active alarms': 1 }}>
      <section className="cell">
        <div className="row">
          Saved view · In flight{' '}
          {changed && (
            <>
              <StateChip state="Watch">Modified</StateChip>
              <Button onClick={() => save({ active, host })}>Save</Button>
              <Button
                onClick={() => {
                  set(saved.active)
                  choose(saved.host)
                }}
              >
                Reset
              </Button>
            </>
          )}
        </div>
        <fieldset className="row">
          <legend>Host · Applies immediately</legend>
          {['All', 'north', 'south', 'east'].map((x) => (
            <label key={x}>
              <span className="reticle">
                <input
                  type="radio"
                  name="host"
                  checked={host === x}
                  onChange={() => choose(x)}
                />
              </span>
              {x}
            </label>
          ))}
        </fieldset>
        <div className="row">
          <Button autoFocus={focus} ref={trigger} onClick={() => edit(active)}>
            <Count label="Filters" n={active.length + Number(host !== 'All')} />
          </Button>
          {[...active, ...(host === 'All' ? [] : [host])].map((x) => (
            <Button
              key={x}
              aria-label={'Remove ' + x}
              onClick={() => {
                if (x === host) choose('All')
                else set(active.filter((y) => y !== x))
                close()
              }}
            >
              {x} ×
            </Button>
          ))}
          <Button
            onClick={() => {
              choose('All')
              set([])
              close()
            }}
          >
            Clear filters
          </Button>
        </div>
        {draft && (
          <Sheet title="Filter queue" cancel="Cancel" close={close}>
            <fieldset className="stack">
              <legend>Pending states · Match any</legend>
              {['Running', 'Queued', 'Complete'].map((x) => (
                <label key={x}>
                  <span className="reticle">
                    <input
                      type="checkbox"
                      checked={draft.includes(x)}
                      onChange={() =>
                        edit(
                          draft.includes(x)
                            ? draft.filter((y) => y !== x)
                            : [...draft, x],
                        )
                      }
                    />
                  </span>
                  {x}
                </label>
              ))}
            </fieldset>
            Applied · {active.join(', ') || 'All states'}
            <Button
              primary
              onClick={() => {
                set(draft)
                close()
                requestAnimationFrame(() =>
                  document.getElementById(selected)?.focus(),
                )
              }}
            >
              Apply
            </Button>
          </Sheet>
        )}
      </section>
      <div className="row" role="status">
        <Count label="Matches" n={rows.length} />
        <Count label="All runs" n={jobs.length} />
        <Button onClick={() => fail(!error)}>
          {error ? 'Retry' : 'Simulate refresh failure'}
        </Button>
        {error
          ? 'Refresh failed · Last known results'
          : !rows.length && 'No matches in this view'}
      </div>
      {['east', 'north', 'south'].map((h) => (
        <section key={h} className="cell">
          <div className="row">
            <h2>{h}</h2>
            <Count label="Matched" n={rows.filter((r) => r[1] === h).length} />
            <Count label="Total" n={jobs.filter((r) => r[1] === h).length} />
          </div>
          {rows
            .filter((r) => r[1] === h)
            .sort()
            .map(([name, , state]) => (
              <Button
                key={name}
                id={name.replaceAll(' ', '-')}
                aria-pressed={selected === name.replaceAll(' ', '-')}
                onClick={(e) => pick(e.currentTarget.id)}
              >
                {name} · {state}
              </Button>
            ))}
        </section>
      ))}
      {rows
        .filter((r) => r[0].replaceAll(' ', '-') === selected)
        .map(([title, h, state]) => (
          <Work
            key={title}
            panel
            record={{ ...run, title, state, values: { Host: h } }}
          />
        ))}{' '}
    </Screen>
  )
}

export const HostQueue = () => <Queue />
export const HostAndStates = () => <Queue initialHost="north" />
export const PendingChanges = () => (
  <Queue pending initialHost="north" selection="Coastal-replay" />
)
export const NoMatches = () => <Queue initialHost="east" />
export const FailedRefresh = () => <Queue failed />
export const ClearedFilters = () => <Queue states={[]} />
export const SelectedRecord = () => <Queue selection="Coastal-replay" />
export const KeyboardFocus = () => <Queue focus />

export const ManyItems = () => <Queue jobs={replayQueue} />

export const AppliedSelection = () => (
  <Queue initialHost="north" states={['Running']} selection="Coastal-replay" />
)
