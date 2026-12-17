import { RecordText } from '@afakt/ui'
import React, { useState } from 'react'
import { ScreenShell, useLocked, useWorkspace } from '@afakt/fixtures'
import { RecordSurfacesValue as Value } from '@afakt/ui'
import { Time } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { Progress } from '@afakt/ui'
import {
  SbC14PlanningScreensIssues as issues,
  SbC14PlanningScreensEpics as epics,
  SbC14PlanningScreensWindows as windows,
  SbC14PlanningScreensMilestones as milestones,
  SbC14PlanningScreensMessages as messages,
  SbC14PlanningScreensStartup as startup,
} from '@afakt/fixtures'
import './planning.css'

type Mode = 'Typical' | 'Busy' | 'Empty'
function Count({ label, n }: { label: string; n: number }) {
  return (
    <span className="pl-count">
      {label}
      <b data-zero={!n}>{n}</b>
    </span>
  )
}
function State({ name }: { name: string }) {
  return (
    <StatusChip
      state={
        ['Blocked', 'Late', 'At risk', 'Over capacity'].includes(name)
          ? 'Watch'
          : ['Done', 'Reached', 'Accepted'].includes(name)
            ? 'Ended'
            : 'Routine'
      }
    >
      {name}
    </StatusChip>
  )
}
function Blank({ children }: { children: React.ReactNode }) {
  return <div className="pl-box">{children}</div>
}
function Work({ mode, board }: { mode: Mode; board: boolean }) {
  const locked = useLocked()
  const rows = issues.slice(0, mode === 'Empty' ? 0 : mode === 'Busy' ? 12 : 6)
  const [accepted, setAccepted] = useState(false)
  const [finished, setFinished] = useState<string[]>([])
  const state = (row: (typeof issues)[number]) =>
    finished.includes(row[0])
      ? 'Done'
      : row[1] === 'Blocked' && finished.includes(issues[0][0])
        ? 'In progress'
        : row[1]
  const done = rows.filter((row) => state(row) === 'Done').length
  function card(row: (typeof issues)[number]) {
    const [title, , owner, points, test] = row
    const status = state(row)
    return (
      <article className="pl-box" key={title}>
        {!board && <State name={status} />}
        <h3>{title}</h3>
        <div className="pl-line">
          {owner}
          <Count label="Points" n={points} />
        </div>
        {status === 'Blocked' && (
          <span className="muted">Needs {issues[0][0]}</span>
        )}
        <details>
          <summary>Acceptance check</summary>
          <p>{test}</p>
          {!locked && status !== 'Done' && (
            <Button
              disabled={status === 'Blocked'}
              onClick={() => setFinished([...finished, title])}
            >
              Verified · Move to done
            </Button>
          )}
        </details>
      </article>
    )
  }
  return (
    <>
      <h1>{board ? 'Flight recovery rollout' : epics[0][0]}</h1>
      <div className="pl-line">
        <State
          name={
            rows.length
              ? board
                ? 'Observing'
                : accepted
                  ? 'Accepted'
                  : 'Active'
              : board
                ? 'Waiting'
                : 'Planned'
          }
        />
        {board ? (
          <>
            Planner · Alex Diaz{' '}
            <span>
              Start by <Time iso={startup} date />
            </span>
          </>
        ) : (
          <RecordText>Reliable flights / Alex Diaz · Due Dec 18</RecordText>
        )}
      </div>
      <p>
        {board
          ? 'Track checkpoint delivery through the December cycle.'
          : 'Resume a wave after relaunch with the same score, formation and upgrades.'}
      </p>
      <div className="pl-line" aria-live="polite">
        <Count label="Issues" n={rows.length} />
        <Count label="Done" n={done} />
        {!!rows.length && (
          <Progress
            aria-label="Issues completed"
            value={done}
            max={rows.length}
          />
        )}
        {!locked && !board && (
          <Button
            disabled={accepted || !rows.length || done !== rows.length}
            onClick={() => setAccepted(true)}
          >
            {accepted ? 'Accepted' : 'Accept capability'}
          </Button>
        )}
      </div>
      {!rows.length ? (
        <Blank>
          {board
            ? 'No members yet. Select issues before requesting admission.'
            : 'No child issues yet. Add work to verify checkpoint recovery.'}
        </Blank>
      ) : board ? (
        <div className="pl-board">
          {['Planned', 'In progress', 'Blocked', 'Done'].map((lane) => {
            const group = rows.filter((row) => state(row) === lane)
            return (
              <section key={lane}>
                <Count label={lane} n={group.length} />
                {group.map(card)}
              </section>
            )
          })}
        </div>
      ) : (
        <div className="pl-grid">{rows.map(card)}</div>
      )}
    </>
  )
}
function Initiative({ mode }: { mode: Mode }) {
  const locked = useLocked()
  const [items, setItems] = useState(
    epics.slice(0, mode === 'Empty' ? 0 : mode === 'Busy' ? 5 : 3),
  )
  const next = epics[items.length]
  return (
    <>
      <h1>Reliable flights</h1>
      <div className="pl-line">
        <State name={items.length ? 'Active' : 'Proposed'} />
        <RecordText>Alex Diaz · Target Mar 31, 2027</RecordText>
      </div>
      <p>Increase the share of interrupted flights that players finish.</p>
      <div className="pl-grid">
        {['Baseline', 'Current', 'Target'].map((label, i) => (
          <div className="pl-box" key={label}>
            <span className="muted">{label}</span>
            <strong><RecordText>{[62, 74, 90][i]}</RecordText>%</strong>
            <Progress aria-label={label} value={[62, 74, 90][i]} />
          </div>
        ))}
      </div>
      <div className="pl-line">
        <Count label="Epics" n={items.length} />
        {!locked && next && (
          <details>
            <summary>Add epic</summary>
            <p><RecordText>{next[0]}</RecordText></p>
            <Button onClick={() => setItems([...items, next])}>Confirm</Button>
          </details>
        )}
      </div>
      {!items.length && (
        <Blank>
          No capabilities assigned. Add the first epic to this initiative.
        </Blank>
      )}
      {items.map(([title, owner, date, status, test]) => (
        <article className="pl-row" key={title}>
          <div>
            <h3>{title}</h3>
            {test}
          </div>
          <span>
            {owner} · <RecordText>{date}</RecordText>
          </span>
          <State name={status} />
        </article>
      ))}
    </>
  )
}
function Roadmap({ mode }: { mode: Mode }) {
  const rows = windows.filter(
    ([month], i) =>
      mode === 'Busy' || (mode === 'Typical' && (i < 3 || month === 'Undated')),
  )
  return (
    <>
      <h1>Flight continuity</h1>
      <div className="pl-line">
        <State name={rows.length ? 'Published' : 'Draft'} />
        <RecordText>Dec 2026 – Mar 2027 · Alex Diaz</RecordText>{' '}
        <Count label="Outcomes" n={rows.length} />
      </div>
      {!rows.length ? (
        <Blank>
          No outcomes scheduled. Choose an initiative to start the roadmap.
        </Blank>
      ) : (
        <div className="pl-board">
          {['December', 'January', 'February', 'March', 'Undated'].map(
            (month) => (
              <section key={month}>
                <h2 className="tbhbdev-label">◇ {month}</h2>
                {rows
                  .filter((row) => row[0] === month)
                  .map(([, range, title, type, dependency]) => (
                    <article className="pl-box" key={title}>
                      <span className="eyebrow">{type}</span>
                      <h3>{title}</h3>
                      <span className="mono">{range}</span>
                      <span className="muted">{dependency}</span>
                    </article>
                  ))}
              </section>
            ),
          )}
        </div>
      )}
    </>
  )
}
function Milestones({ mode }: { mode: Mode }) {
  const rows = milestones.filter(
    ([, , , status], index) =>
      mode === 'Busy' || (mode === 'Typical' && status !== 'Late' && index < 4),
  )
  return (
    <>
      <h1>Delivery milestones</h1>
      <div className="pl-line">
        <RecordText>Flight continuity · Dec 2026 – Mar 2027</RecordText>{' '}
        <Count label="Milestones" n={rows.length} />
      </div>
      {!rows.length && (
        <Blank>
          No targets yet. Set a delivery date and define what proves completion.
        </Blank>
      )}
      {rows.map(([title, target, forecast, status, proof, left]) => (
        <article className="pl-row" key={title}>
          <div>
            <State name={status} />
            <h3>{title}</h3>
            <span className="muted">Alex Diaz · {proof}</span>
          </div>
          <span>
            Target · <Value value={target} />
            <br />
            {left ? 'Forecast' : 'Reached'} · <Value value={forecast} />
          </span>
          <Count label="Remaining issues" n={left} />
        </article>
      ))}
    </>
  )
}
function Cycles({ mode }: { mode: Mode }) {
  const locked = useLocked()
  const rows = issues.slice(0, mode === 'Empty' ? 0 : mode === 'Busy' ? 12 : 6)
  const [selected, setSelected] = useState<string[]>([])
  const capacity = 20
  const current = rows.filter((row) => row[1] !== 'Planned')
  const remaining = rows.filter((row) => row[1] === 'Planned')
  const load = (group: typeof rows) => group.reduce((n, row) => n + row[3], 0)
  const upcoming = remaining.filter((row) => selected.includes(row[0]))
  return (
    <>
      <h1>Flight team cycles</h1>
      <p><RecordText>Alex Diaz · December 2026 · America/New_York</RecordText></p>
      <div className="pl-grid" aria-live="polite">
        {[current, upcoming].map((group, i) => (
          <article className="pl-box" key={i}>
            <h3><RecordText>{i ? 'Upcoming · Dec 21 – 31' : 'Current · Dec 7 – 20'}</RecordText></h3>
            <div className="pl-line">
              <Count label="Points" n={load(group)} />
              <Count label="Capacity" n={capacity} />
            </div>
            <Progress
              aria-label="Capacity used"
              value={Math.min(capacity, load(group))}
              max={capacity}
            />
            {load(group) > capacity && <State name="Over capacity" />}
            {i === 0 ? (
              <div className="pl-line">
                <Count label="At start" n={group.length} />
                <Count
                  label="Done"
                  n={group.filter((r) => r[1] === 'Done').length}
                />
              </div>
            ) : (
              <Count label="Selected issues" n={group.length} />
            )}
            {group.map((row) => (
              <div className="pl-line" key={row[0]}>
                <State name={row[1]} />
                {row[0]}
              </div>
            ))}
          </article>
        ))}
      </div>
      <Count label="Still in backlog" n={remaining.length - selected.length} />
      {!remaining.length && (
        <Blank>
          No issues to schedule. Refine incoming work before selecting scope.
        </Blank>
      )}
      {remaining.map(([title, , , points]) => {
        const added = selected.includes(title)
        return (
          <div key={title} className="pl-row">
            <h3>{title}</h3>
            <Count label="Points" n={points} />
            {!locked && <Button
              aria-label={
                (added ? 'Return to backlog' : 'Move to upcoming cycle') +
                ' · ' +
                title
              }
              onClick={() =>
                setSelected(
                  added
                    ? selected.filter((t) => t !== title)
                    : [...selected, title],
                )
              }
            >
              {added ? 'Return to backlog' : 'Move to upcoming'}
            </Button>}
          </div>
        )
      })}
    </>
  )
}
function Queue({ mode, triage }: { mode: Mode; triage: boolean }) {
  const locked = useLocked()
  const [rows, setRows] = useState(
    messages
      .filter(
        (message) =>
          !triage || message[1] !== 'Checkpoint restore needs review',
      )
      .slice(0, mode === 'Empty' ? 0 : mode === 'Busy' ? 8 : 3),
  )
  const [notice, setNotice] = useState('')
  return (
    <>
      <h1>{triage ? 'Issue triage' : 'Planning inbox'}</h1>
      <div className="pl-line">
        <Count label={triage ? 'Awaiting review' : 'Unread'} n={rows.length} />
        {triage
          ? 'Triage owner · Alex Diaz'
          : 'Mentions and requests for Alex Diaz'}
      </div>
      <div role="status">{notice}</div>
      {!rows.length && (
        <Blank>
          {triage
            ? 'No reports waiting for review. New reports appear here before refinement.'
            : 'All caught up. New mentions and review requests appear here.'}
        </Blank>
      )}
      {rows.map(([from, title, body, iso]) => (
        <article className="pl-row" key={title}>
          <div>
            <h3>{title}</h3>
            {body}
            {triage && (
              <div className="pl-line">
                <State name="Backlog" />
                <StatusChip state="Unknown">Unassessed</StatusChip>Unassigned
              </div>
            )}
          </div>
          <div className="muted">
            {from}
            <br />
            <Time iso={iso} date />
          </div>
          {!locked && <Button
            onClick={() => {
              setRows(rows.filter((row) => row[1] !== title))
              setNotice(
                title +
                  (triage ? ' submitted for refinement.' : ' marked as read.'),
              )
            }}
          >
            {triage ? 'Submit for refinement' : 'Mark as read'}
          </Button>}
        </article>
      ))}
    </>
  )
}
const screens = {
  'Plan board': (mode: Mode) => <Work mode={mode} board />,
  'Epic detail': (mode: Mode) => <Work mode={mode} board={false} />,
  'Initiative detail': (mode: Mode) => <Initiative mode={mode} />,
  Roadmap: (mode: Mode) => <Roadmap mode={mode} />,
  Milestones: (mode: Mode) => <Milestones mode={mode} />,
  Cycles: (mode: Mode) => <Cycles mode={mode} />,
  Inbox: (mode: Mode) => <Queue mode={mode} triage={false} />,
  Triage: (mode: Mode) => <Queue mode={mode} triage />,
}
const navigation = {
  'Plan board': 'Plan board',
  'Epic detail': 'Epics',
  'Initiative detail': 'Initiatives',
  Roadmap: 'Roadmap',
  Milestones: 'Milestones',
  Cycles: 'Cycles',
  Inbox: 'Inbox',
  Triage: 'Triage',
}

export function Planning({
  screen: initial,
  mode,
}: {
  screen: keyof typeof screens
  mode: Mode
}) {
  const { page, navigate } = useWorkspace(initial, navigation)
  return (
    <div onClick={navigate}>
      <ScreenShell key={page} defaultCurrent={navigation[page]} showHeading={false}>
        <div className="pl-screen">
          <div className="eyebrow">Planning / {page}</div>
          {screens[page](mode)}
        </div>
      </ScreenShell>
    </div>
  )
}
