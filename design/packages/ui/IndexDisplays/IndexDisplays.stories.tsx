import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { RecordText } from '../RecordText/RecordText'
import { SbC32PatternStatesBComparisons as comparisons } from '@afakt/fixtures'
import { AppShell } from '../AppShell/AppShell'
import React from 'react'
import { useState } from 'react'
import { Screen, Work, Sheet, Count } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StatusChip } from '../StatusChip/StatusChip'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { SbC09PatternsRun as run, SbC09PatternsTasks as tasks } from '@afakt/fixtures'
export default {
  title: 'Patterns/Index displays',
  parameters: { layout: 'fullscreen' },
}

import { Sparkline } from '../Sparkline/Sparkline'
import './IndexDisplays.css'
function IssueIndex({
  initialLayout = "List",
  initialGroup = "Stage",
  initialSort = "Title",
  initialOwner = "All",
  initialArticle = false,
  initialFocus = false,
  initialMore = false,
  initialFilter = false,
  initialDetail = false,
  initialMode = 'Live',
  initialSelected = 0,
  initialBusy = false,
  initialMessage = '',
}) {
  const [view, set] = useState({
      layout: initialLayout,
      group: initialGroup,
      owner: initialOwner,
      sort: initialSort,
      name: 'Winter review',
    }),
    [saved, save] = useState(view),
    [selected, pick] = useState(initialSelected),
    [more, add] = useState(initialMore),
    [filter, show] = useState(initialFilter),
    [detail, open] = useState(initialDetail),
    [mode, status] = useState(initialMode),
    [moves, update] = useState<Record<number, string>>({}),
    [message, say] = useState(initialMessage),
    [busy, wait] = useState(initialBusy)
  const rows = tasks
    .slice(0, more ? 5 : 4)
    .map(([title, owner, stage, points, cycle], id) => ({
      title,
      Owner: owner,
      Stage: moves[id] || stage,
      Cycle: cycle,
      id,
      points,
    }))
  const visible = rows
    .filter((r) => view.owner === 'All' || view.owner === r.Owner)
    .sort((a, b) =>
      view.sort === 'Title' ? a.title.localeCompare(b.title) : a.id - b.id,
    )
  const key = view.group as 'Stage' | 'Owner' | 'Cycle'
  const groups = [...new Set(visible.map((r) => r[key]))]
  const ordered = groups.flatMap((g) => visible.filter((r) => r[key] === g))
  const index = ordered.findIndex((r) => r.id === selected)
  const row = rows[selected]
  function move(id: number, stage: string) {
    if (busy) return
    if (rows[id].Owner !== 'Ada') {
      say('Move denied · Only the owner can move this issue.')
      return
    }
    wait(true)
    say('Moving to ' + stage + '…')
    setTimeout(() => {
      update({ ...moves, [id]: stage })
      say('Moved to ' + stage)
      wait(false)
    }, 800)
  }
  return (
    <Screen
      title="Flight controls · Issues"
      scope="Issues"
      counts={{ 'Active alarms': 1 }}
    >
      <section className="cell">
        <a href="#contributors">Inspect contributing issues</a>
        <Sparkline
          label="Verification"
          values={[2, 3, 5]}
          target={6}
          unit="checks/h" reported={exampleTimes.reported}
        />
        <div className="row">
          <Count label="Scope" n={rows.length} />
          {mode !== 'Missing coverage' && (
            <Count label="Matches" n={mode === 'Live' ? visible.length : 0} />
          )}
          <Button onClick={() => show(true)}>Filters · {view.owner}</Button>
          {['List', 'Board'].map((layout) => (
            <Button
              key={layout}
              aria-pressed={view.layout === layout}
              onClick={() => set({ ...view, layout })}
            >
              {layout}
            </Button>
          ))}
          {initialBusy && busy && (
            <Button onClick={() => {
              update({ [selected]: 'Review' })
              say('Moved to Review')
              wait(false)
            }}>Confirm move</Button>
          )}
          {!more && <Button onClick={() => add(true)}>Show new items</Button>}
        </div>
        {filter && (
          <Sheet title="View settings" close={() => show(false)}>
            {Object.entries({
              owner: ['All', 'Ada', 'Iris', 'Kai'],
              group: ['Stage', 'Owner', 'Cycle'],
              sort: ['Title', 'Priority'],
            }).map(([k, options]) => (
              <label key={k}>
                {k}{' '}
                <span className="reticle">
                  <select
                    value={view[k as keyof typeof view]}
                    onChange={(e) => set({ ...view, [k]: e.target.value })}
                  >
                    {options.map((o) => (
                      <option key={o}>{o}</option>
                    ))}
                  </select>
                </span>
              </label>
            ))}
            <label>
              View name
              <span className="reticle">
                <input
                  value={view.name}
                  onChange={(e) => set({ ...view, name: e.target.value })}
                />
              </span>
            </label>
            <Button
              disabled={!view.name.trim()}
              onClick={() => {
                save(view)
                show(false)
              }}
            >
              Save view
            </Button>
            <Button onClick={() => set(saved)}>Restore {saved.name}</Button>
          </Sheet>
        )}
        <label>
          Coverage{' '}
          <span className="reticle">
            <select value={mode} onChange={(e) => status(e.target.value)}>
              {['Live', 'Quiet queue', 'Missing coverage'].map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
          </span>
        </label>
      </section>
      <div className="row">
        <StatusChip state="Alarm">P1 · Runner offline</StatusChip>Restore north
        · Factory
      </div>
      <details open={initialArticle} className="cell">
        <summary>
          <RecordText>Coastal route guide · Revision 7 · Verification limits</RecordText>
        </summary>
        <article>
          <h2>Verification limits</h2>
          <p>
            Run all six checks before moving a route to Done. If a runner
            disconnects, restore it and repeat the interrupted check.
          </p>
        </article>
      </details>
      <div role="status">{message}</div>
      {mode !== 'Live' ? (
        mode === 'Quiet queue' ? (
          'No queued issues'
        ) : (
          <>
            Unknown · Last good <Time iso={sample.lastGood} />
            <Button onClick={() => status('Live')}>Retry</Button>
          </>
        )
      ) : !visible.length ? (
        <Button onClick={() => set({ ...view, owner: 'All' })}>
          No matches · Clear filters
        </Button>
      ) : (
        <>
          <div
            id="contributors"
            tabIndex={-1}
            className={view.layout === 'Board' ? 'pairing' : 'stack'}
          >
            {groups.map((g) => (
              <details
                open
                className="cell"
                key={g}
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  const id = e.dataTransfer.getData('application/x-flight')
                  if (key === 'Stage' && id && rows[+id]) move(+id, g)
                }}
              >
                <summary>
                  <Count
                    label={g}
                    n={visible.filter((r) => r[key] === g).length}
                  />
                </summary>
                {ordered
                  .filter((r) => r[key] === g)
                  .map((r) => (
                    <article
                      key={r.id}
                      draggable={key === 'Stage'}
                      onDragStart={(e) =>
                        e.dataTransfer.setData(
                          'application/x-flight',
                          String(r.id),
                        )
                      }
                      className={
                        view.layout === 'List'
                          ? 'cell issue-comparison'
                          : 'cell'
                      }
                    >
                      <div className="row">
                        <Button
                          autoFocus={initialFocus && r.id === selected}
                          id={'issue-' + r.id}
                          aria-pressed={selected === r.id}
                          onClick={() => pick(r.id)}
                        >
                          {r.title}
                        </Button>
                        <Button
                          onClick={() => {
                            pick(r.id)
                            open(true)
                          }}
                        >
                          Open
                        </Button>
                      </div>
                      <div className="row">
                        <RecordText>{r.Owner} · {r.Stage} · Priority {r.id + 1} · Due{' '}</RecordText>
                        <Time date iso={sample.due} />
                        {r.id === 1 && (
                          <StatusChip state="Watch">Late</StatusChip>
                        )}
                      </div>
                      <div className="row">
                        <Count
                          label="Checks passed"
                          n={r.Stage === 'Done' ? 6 : 5}
                        />
                        <Count label="Target" n={6} />
                        <Time iso={sample.snapshot} />
                        <label>
                          Move to stage{' '}
                          <span className="reticle">
                            <select
                              disabled={busy}
                              value={r.Stage}
                              onChange={(e) => move(r.id, e.target.value)}
                            >
                              {['Ready', 'Review', 'Done'].map((s) => (
                                <option key={s}>{s}</option>
                              ))}
                            </select>
                          </span>
                        </label>
                      </div>
                    </article>
                  ))}
              </details>
            ))}
          </div>
          {index >= 0 && (
            <>
              <div className="row" role="status">
                <RecordText>Issue {index + 1} of {ordered.length}</RecordText>
                <Button
                  disabled={!index}
                  onClick={() => pick(ordered[index - 1].id)}
                >
                  Previous
                </Button>
                <Button
                  disabled={index === ordered.length - 1}
                  onClick={() => pick(ordered[index + 1].id)}
                >
                  Next
                </Button>
              </div>
              <Work
                record={{
                  ...run,
                  kind: 'Issue',
                  id: 'route-' + selected,
                  title: row.title,
                  state: row.Stage,
                  values: {
                    Parent: 'Coastal routes',
                    Points: row.points ?? 'No estimate',
                    Owner: row.Owner,
                  },
                }}
              />
              {detail && (
                <Sheet
                  title={row.title}
                  close={() => {
                    open(false)
                    requestAnimationFrame(() =>
                      document.getElementById('issue-' + selected)?.focus(),
                    )
                  }}
                >
                  Session statement · Verify the turn radius on the coastal
                  route.
                  <Work record={run} />
                </Sheet>
              )}
            </>
          )}
        </>
      )}
    </Screen>
  )
}

export const StageComparison = () => <IssueIndex />
export const StageBoard = () => <IssueIndex initialLayout="Board" />
export const GroupedByOwner = () => (
  <IssueIndex initialGroup="Owner" initialMore />
)
export const CycleBoard = () => (
  <IssueIndex initialGroup="Cycle" initialLayout="Board" initialSort="Priority" />
)
export const FilteredList = () => <IssueIndex initialOwner="Ada" />
export const ViewSettings = () => <IssueIndex initialFilter />
export const QuietQueue = () => <IssueIndex initialMode="Quiet queue" />
export const NoMatches = () => <IssueIndex initialOwner="Kai" />
export const MissingCoverage = () => <IssueIndex initialMode="Missing coverage" />
export const IssueDetail = () => <IssueIndex initialDetail initialSelected={1} />
export const MoveDenied = () => (
  <IssueIndex initialSelected={1} initialMessage="Move denied · Only the owner can move this issue." />
)
export const MovePending = () => (
  <IssueIndex initialBusy initialMessage="Moving to Review…" />
)
export const ArticlePreview = () => <IssueIndex initialArticle />
export const KeyboardFocus = () => <IssueIndex initialFocus />

function Comparison({ scope }: { scope: keyof typeof comparisons }) {
  const rows = comparisons[scope]
  return (
    <AppShell defaultCollapsed defaultCurrent={scope} showHeading={false}>
      <div className="flow-demo">
        <h1>{scope}</h1>
        <div className="row">
          <Count label="Scope" n={rows.length} />
          <Time date iso={sample.snapshot} />
        </div>
        {rows.map(([title, facts]) => (
          <article className="cell issue-comparison" key={title}>
            <h2><RecordText>{title}</RecordText></h2>
            <p><RecordText>{facts}</RecordText></p>
          </article>
        ))}
      </div>
    </AppShell>
  )
}

export const Products = () => <Comparison scope="Catalog" />
export const Hosts = () => <Comparison scope="Hosts" />
export const Metrics = () => <Comparison scope="Metric detail" />
export const Decisions = () => <Comparison scope="Decision records" />
export const Documents = () => <Comparison scope="Reading a document" />
export const LiveUpdate = () => (
  <IssueIndex initialSelected={1} initialFocus initialMore />
)
