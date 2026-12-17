import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { RecordText } from '../RecordText/RecordText'
import { SbC32PatternStatesBDraftComment as draftComment, SbC32PatternStatesBReplayTasks as replayTasks } from '@afakt/fixtures'
import React, { useState } from 'react'
import { Count, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StatusChip } from '../StatusChip/StatusChip'
import { RangeIndicator } from '../RangeIndicator/RangeIndicator'
import { AppShell } from '../AppShell/AppShell'
import { Time } from '../Time/Time'
import { SbC10PatternsRecords as records, SbC10PatternsRevision as revision } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  title: 'Patterns/Work items',
  parameters: { layout: 'fullscreen' },
}
const order = [0, 1, 4, 9, 10, 11]
const routes: Record<string, string[][]> = {
  Backlog: [['Refine', 'Refinement']],
  Refinement: [['Start work', 'Work']],
  Work: [['Verify result', 'Closure']],
  Closure: [
    ['Close issue', 'Closed'],
    ['Reopen', 'Work'],
  ],
  Draft: [['Add to queue', 'To do']],
  'To do': [['Mark ready', 'Ready']],
  Ready: [
    ['Launch review', 'Review'],
    ['Checks failed', 'Fix'],
    ['Policy approval', 'Merge'],
  ],
  Review: [
    ['Go · Recommend merge', 'Merge'],
    ['Block', 'Fix'],
    ['Interrupt', 'Ready'],
  ],
  Fix: [['Repair complete', 'Ready']],
  Merge: [
    ['Merge revision', 'Merged'],
    ['Outside push', 'Ready'],
    ['Repair', 'Fix'],
  ],
}
function ItemDetail({
  initialMany = false,
  initialIndex = 0,
  initialIssue = 'Backlog',
  initialPr = 'Draft',
  initialBlocked = false,
  initialEligible = false,
  initialAuthority = false,
  initialRev = 4,
  initialConflict = false,
  initialSheet = '',
}) {
  const [index, pick] = useState(initialIndex),
    [issue, setIssue] = useState(initialIssue),
    [pr, setPr] = useState(initialPr),
    [blocked, block] = useState(initialBlocked),
    [eligible, permit] = useState(initialEligible),
    [authority, grant] = useState(initialAuthority),
    [rev, push] = useState(initialRev),
    [seen, read] = useState(4),
    [children, add] = useState(initialMany ? replayTasks : ['Collect replay trace']),
    [done, check] = useState<string[]>([]),
    [comments, save] = useState<{ id: number; text: string; time: string }[]>(
      [],
    ),
    [drafts, edit] = useState<Record<number, string>>(initialConflict ? { [initialIndex]: draftComment } : {}),
    [conflict, change] = useState(initialConflict),
    [sheet, show] = useState(initialSheet),
    [message, say] = useState('')
  const previous = React.useRef(0)
  function record(text: string) {
    save((old) => [...old, { id: index, text, time: new Date().toISOString() }])
    say(text)
  }
  function go(i: number) {
    if (index >= 0) previous.current = index
    pick(i)
    say('')
    requestAnimationFrame(() =>
      document
        .getElementById(i < 0 ? 'row-' + previous.current : 'item-title')
        ?.focus(),
    )
  }
  const r = records[order[index]],
    stage = index === 0 ? issue : pr,
    terminal = ['Closed', 'Merged', 'Transferred'].includes(stage),
    stale = rev !== seen
  function route(label: string, next: string) {
    if (label === 'Outside push') push(rev + 1)
    if (index === 0) setIssue(next)
    else setPr(next)
    record(label + ' → ' + next)
  }
  return (
    <AppShell
      key={index}
      defaultCollapsed
      defaultCurrent={
        index === 1
          ? 'Pull requests'
          : index === 2
            ? 'Catalog'
            : index === 3
              ? 'Hosts'
              : index === 4
                ? 'Metric detail'
                : index === 5
                  ? 'Reading a document'
                  : 'Issues'
      }
      showHeading={false}
    >
      <div className="flow-demo">
        {!r ? (
          <>
            <h1>Navigation index</h1>
            {order.map((n, i) => (
              <Button id={'row-' + i} key={n} onClick={() => go(i)}>
                {records[n].kind} · {records[n].title}
              </Button>
            ))}
          </>
        ) : (
          <>
            <div className="row">
              <Button onClick={() => go(-1)}>Back to index</Button>
              <Button disabled={!index} onClick={() => go(index - 1)}>
                Previous
              </Button>
              <Button
                disabled={index === order.length - 1}
                onClick={() => go(index + 1)}
              >
                Next
              </Button>
              <span role="status">
                <RecordText>Item {index + 1} of {order.length} · {message}</RecordText>
              </span>
            </div>
            <span className="signal">
              <RecordText>{r.kind} / {r.id}</RecordText>
            </span>
            <h1 id="item-title" tabIndex={-1}>
              <RecordText>{r.title}</RecordText>
            </h1>
            {index < 2 ? (
              <>
                <section className="cell">
                  <div className="row">
                    <StatusChip
                      state={
                        terminal
                          ? 'Ended'
                          : (index === 0 && blocked) || stage === 'Fix'
                            ? 'Watch'
                            : 'Routine'
                      }
                    >
                      {index === 0
                        ? (blocked ? 'Blocked' : terminal ? issue : 'Open') +
                          ' · ' +
                          issue
                        : pr === 'Review'
                          ? 'Reviewing'
                          : pr}
                    </StatusChip>
                    Mina Patel ·{' '}
                    {index === 0 && blocked
                      ? 'Waiting on receiver trace'
                      : 'No deadline · safe to wait'}
                  </div>
                  {index === 1 && !terminal && (
                    <>
                      <p>
                        <RecordText>flight/restore → main · Revision {rev} ·{' '}
                        {rev === 4 ? revision : 'New receiver checkpoint'}</RecordText>
                      </p>
                      {stale && (
                        <div role="alert">
                          Decision blocked · Revision changed{' '}
                          <Button onClick={() => read(rev)}>
                            Read revision {rev}
                          </Button>
                        </div>
                      )}
                      {pr === 'Ready' && (
                        <label>
                          <input
                            type="checkbox"
                            checked={eligible}
                            onChange={() => permit(!eligible)}
                          />{' '}
                          Launch eligible
                        </label>
                      )}
                      {pr === 'Merge' && (
                        <label>
                          <input
                            type="checkbox"
                            checked={authority}
                            onChange={() => grant(!authority)}
                          />{' '}
                          Merge authority confirmed
                        </label>
                      )}
                    </>
                  )}
                  {!terminal && (
                    <div className="row">
                      {routes[stage].map(([label, next]) => (
                        <Button
                          key={label}
                          disabled={
                            index === 0
                              ? blocked
                              : (stale && label !== 'Outside push') ||
                                (next === 'Review' && !eligible) ||
                                (next === 'Merged' && !authority)
                          }
                          onClick={() => route(label, next)}
                        >
                          {label}
                        </Button>
                      ))}
                      {index === 0 ? (
                        <>
                          <Button
                            onClick={() => {
                              block(!blocked)
                              record(
                                blocked
                                  ? 'Unblocked'
                                  : 'Blocked by missing trace',
                              )
                            }}
                          >
                            {blocked ? 'Unblock' : 'Block'}
                          </Button>
                          <Button
                            disabled={blocked}
                            onClick={() => route('Transfer', 'Transferred')}
                          >
                            Transfer
                          </Button>
                        </>
                      ) : (
                        <>
                          <Button
                            onClick={() => {
                              push(rev + 1)
                              setPr('Ready')
                              record('Outside push → Ready')
                            }}
                          >
                            Receive revision
                          </Button>
                          <Button onClick={() => route('Close', 'Closed')}>
                            Close request
                          </Button>
                        </>
                      )}
                    </div>
                  )}
                </section>
                {index === 0 ? (
                  <div className="pairing">
                    <section className="cell">
                      <h2>Description</h2>
                      <p>
                        Restore the route within two seconds after reconnecting.
                        Keep the last confirmed point.
                      </p>
                      <div className="row">
                        <Count label="Completed" n={done.length} />
                        <Count label="Total" n={children.length} />
                      </div>
                      {children.map((x) => (
                        <label key={x}>
                          <input
                            disabled={terminal}
                            type="checkbox"
                            checked={done.includes(x)}
                            onChange={(e) => {
                              check(
                                e.target.checked
                                  ? [...done, x]
                                  : done.filter((t) => t !== x),
                              )
                              record('Updated ' + x)
                            }}
                          />{' '}
                          {x}
                        </label>
                      ))}
                      {!terminal && (
                        <form
                          onSubmit={(e) => {
                            e.preventDefault()
                            const field = e.currentTarget.elements.namedItem(
                              'child',
                            ) as HTMLInputElement
                            const text = field.value.trim()
                            if (!text || children.includes(text))
                              return say('Choose a unique child title')
                            add([...children, text])
                            record('Created ' + text)
                            field.value = ''
                          }}
                        >
                          <label>
                            New sub-item
                            <input name="child" required />
                          </label>
                          <Button>Create child</Button>
                        </form>
                      )}
                    </section>
                    <section className="cell">
                      <h2>Properties</h2>
                      <details>
                        <summary>Planning · Mina Patel</summary>
                        <p>
                          <RecordText>{blocked ? 'Blocked' : issue} · High priority · 3
                          points · Telemetry · Navigation · Winter cycle</RecordText>
                        </p>
                      </details>
                      <p>Stated origin · Pilot feedback</p>
                    </section>
                  </div>
                ) : (
                  <section className="cell">
                    <h2><RecordText>Review evidence · Revision {rev}</RecordText></h2>
                    <code>
                      + restore(lastConfirmedPoint,{' '}
                      {rev === 4 ? '3000' : '1800'})
                    </code>
                    <p>
                      <RecordText>Replay · {stage === 'Fix' ? 'Failed' : 'Passing'} · Review{' '}
                      {stage === 'Merge' ? 'accepted for merge' : stage}</RecordText>
                    </p>
                    <Button onClick={() => go(0)}>NAV-81 · Linked issue</Button>
                    {pr === 'Merged' && 'Deployment unverified'}
                  </section>
                )}
                <div className="row">
                  <Button onClick={() => show('Plan')}>
                    Continuous navigation · Credited
                  </Button>
                  <Button onClick={() => show('Run')}>Factory replay</Button>
                  <span>Pilot rollout · Also matches</span>
                </div>
                <section className="cell">
                  <h2>Activity</h2>
                  {comments
                    .filter((c) => c.id === index)
                    .map((c, i) => (
                      <p key={i}>
                        Mina · <Time iso={c.time} /> · {c.text}
                      </p>
                    ))}
                  <label>
                    Comment
                    <textarea
                      value={drafts[index] || ''}
                      onChange={(e) =>
                        edit({ ...drafts, [index]: e.target.value })
                      }
                    />
                  </label>
                  <div className="row">
                    <Button
                      primary
                      disabled={conflict || !drafts[index]?.trim()}
                      onClick={() => {
                        record(drafts[index])
                        edit({ ...drafts, [index]: '' })
                      }}
                    >
                      Post comment
                    </Button>
                    <Button onClick={() => change(!conflict)}>
                      {conflict ? 'Reload and keep draft' : 'Simulate conflict'}
                    </Button>
                  </div>
                  {conflict && (
                    <p role="alert">Record changed · Draft preserved</p>
                  )}
                </section>
              </>
            ) : (
              <>
                <Work record={r} />
                {index === 2 && (
                  <p><RecordText>Release 1.6 · Production healthy · Staging degraded</RecordText></p>
                )}
                {index === 3 && (
                  <Button disabled>
                    Change configuration · Requires administrator
                  </Button>
                )}
                {index === 4 && (
                  <RangeIndicator
                    name="December · Queue"
                    value={18}
                    target={20} lastGood={exampleTimes.lastGood}
                  />
                )}
                {index === 5 && (
                  <article className="cell" style={{ maxWidth: '70ch' }}>
                    <a href="#recovery"><RecordText>Recovery · Revision 4</RecordText></a>
                    <p id="recovery">
                      Store the last confirmed route locally. On reconnect,
                      validate the signature before replaying the checkpoint.
                    </p>
                    <Button onClick={() => show('Source')}>
                      Source · Receiver trace
                    </Button>
                  </article>
                )}
              </>
            )}
            {sheet && (
              <Sheet title={sheet} close={() => show('')}>
                <Work
                  record={
                    records[sheet === 'Plan' ? 7 : sheet === 'Run' ? 2 : 3]
                  }
                />
              </Sheet>
            )}
          </>
        )}
      </div>
    </AppShell>
  )
}

export const IndexAndDetail = () => <ItemDetail />
export const Index = () => <ItemDetail initialIndex={-1} />
export const BlockedIssue = () => (
  <ItemDetail initialBlocked initialIssue="Work" />
)
export const Conflict = () => <ItemDetail initialConflict />
export const PlanCredit = () => <ItemDetail initialSheet="Plan" />
export const LinkedRun = () => <ItemDetail initialSheet="Run" />
export const RefinementIssue = () => <ItemDetail initialIssue="Refinement" />
export const WorkIssue = () => <ItemDetail initialIssue="Work" />
export const ClosureIssue = () => <ItemDetail initialIssue="Closure" />
export const ClosedIssue = () => <ItemDetail initialIssue="Closed" />
export const TransferredIssue = () => <ItemDetail initialIssue="Transferred" />
export const DraftRequest = () => (
  <ItemDetail initialIndex={1} initialPr="Draft" />
)
export const ToDoRequest = () => <ItemDetail initialIndex={1} initialPr="To do" />
export const ReadyRequest = () => (
  <ItemDetail initialIndex={1} initialPr="Ready" />
)
export const ReviewRequest = () => (
  <ItemDetail initialIndex={1} initialPr="Review" />
)
export const FixRequest = () => <ItemDetail initialIndex={1} initialPr="Fix" />
export const MergeRequest = () => (
  <ItemDetail initialIndex={1} initialPr="Merge" />
)
export const MergedRequest = () => (
  <ItemDetail initialIndex={1} initialPr="Merged" />
)
export const ClosedRequest = () => (
  <ItemDetail initialIndex={1} initialPr="Closed" />
)
export const LaunchEligible = () => (
  <ItemDetail initialIndex={1} initialPr="Ready" initialEligible />
)
export const MergeAuthorized = () => (
  <ItemDetail initialIndex={1} initialPr="Merge" initialAuthority />
)
export const OutsidePush = () => (
  <ItemDetail initialIndex={1} initialPr="Ready" initialRev={5} />
)
export const ProductRelease = () => <ItemDetail initialIndex={2} />
export const HostAccess = () => <ItemDetail initialIndex={3} />
export const MetricPeriod = () => <ItemDetail initialIndex={4} />
export const ReadingColumn = () => <ItemDetail initialIndex={5} />
export const Citation = () => (
  <ItemDetail initialIndex={5} initialSheet="Source" />
)
export const ManyChildren = () => <ItemDetail initialMany />
