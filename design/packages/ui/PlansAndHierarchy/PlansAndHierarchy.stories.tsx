import { RecordText } from '../RecordText/RecordText'
import { SbC32PatternStatesBReplayTasks as replayTasks } from '@afakt/fixtures'
import React, { useState } from 'react'
import { Screen, Count, Work, Sheet } from '@afakt/fixtures'
import { Button } from '../Button/Button'
import { StatusChip } from '../StatusChip/StatusChip'
import { SbC10PatternsRecords as records } from '@afakt/fixtures'
import '../Disabled/Disabled.css'

export default {
  title: 'Patterns/Plans and hierarchy',
  parameters: { layout: 'fullscreen' },
}
function Plan({
  initialMany = false,
  initialChecks = false,
  initialParent = 'Recovery',
  initialDest = 'Telemetry',
  initialSheet = '',
  initialMsg = '',
  initialClosed = false,
}) {
  const [parent, move] = useState(initialParent),
    [dest, pick] = useState(initialDest),
    [sheet, show] = useState(initialSheet),
    [tasks, add] = useState(initialMany ? replayTasks : replayTasks.slice(0, 1)),
    [done, check] = useState<string[]>(initialClosed ? tasks : []),
    [msg, say] = useState(initialMsg),
    [closed, close] = useState(initialClosed)
  const parents = ['Recovery', 'Telemetry', 'Backlog']
  const counts = (p: string) =>
    parents.map((x) => x + ' ' + Number(x === p)).join(', ')
  return (
    <Screen title="Continuous navigation" scope="Issues">
      <div className="row">
        <Button onClick={() => show('Ancestors')}>Ancestors</Button>
        {parents.map((x) => (
          <Count key={x} label={x} n={Number(parent === x)} />
        ))}
      </div>
      <div className="pairing">
        <section className="cell">
          <span className="signal">
            {parent} · {parent === 'Backlog' ? 'Unassigned' : 'Epic'}
          </span>
          <h2>Restore route after reconnect</h2>
          <p><RecordText>Filed from Mina’s session · Recover within 2 s · 3 points</RecordText></p>
          <div className="row">
            <Button disabled={closed} onClick={() => show('Move')}>
              Move
            </Button>
            <Button
              disabled={closed}
              onClick={() => {
                if (done.length !== tasks.length)
                  say(
                    'Finish first · ' +
                      tasks.filter((t) => !done.includes(t)).join(', '),
                  )
                else {
                  close(true)
                  say('Issue closed')
                }
              }}
            >
              Close issue
            </Button>
          </div>
          <details open>
            <summary><RecordText>Tasks for NAV-81</RecordText></summary>
            <div className="stack">
              {tasks.map((t) => (
                <label key={t}>
                  <span className="reticle">
                    <input
                      type="checkbox"
                      disabled={closed}
                      checked={done.includes(t)}
                      onChange={(e) =>
                        check(
                          e.target.checked
                            ? [...done, t]
                            : done.filter((x) => x !== t),
                        )
                      }
                    />
                  </span>{' '}
                  {t} · Mina
                </label>
              ))}
              {!closed && (
                <form
                  onSubmit={(e) => {
                    e.preventDefault()
                    const input = e.currentTarget.elements.namedItem(
                      'task',
                    ) as HTMLInputElement
                    const v = input.value.trim()
                    if (v && !tasks.includes(v)) {
                      add([...tasks, v])
                      input.value = ''
                    } else say('Choose a unique task name')
                  }}
                >
                  <label>
                    New child
                    <span className="reticle">
                      <input name="task" required />
                    </span>
                  </label>
                  <Button primary>Create task</Button>
                </form>
              )}
            </div>
          </details>
          <div role="status">{msg}</div>
        </section>
        <section className="cell">
          <h2>Initiative · Continuous navigation</h2>
          <p>
            <RecordText>Mina Patel · Restore in 2 s · Checkpoint milestone{' '}</RecordText>
            <StatusChip state="Watch">Late</StatusChip>
          </p>
          <div className="row">
            {['Planned', 'In progress', 'Blocked', 'Done'].map((x, i) => (
              <Count
                key={x}
                label={x}
                n={[2, closed ? 0 : 1, 1, closed ? 2 : 1][i]}
              />
            ))}
          </div>
          <details open={initialChecks}>
            <summary>Cross-link · Factory checks</summary>
            <Work record={records[2]} />
          </details>
        </section>
      </div>
      {sheet && (
        <Sheet title={sheet} close={() => show('')}>
          <p><RecordText>Continuous navigation / {parent} / NAV-81</RecordText></p>
          {sheet === 'Move' ? (
            <>
              <label>
                New parent{' '}
                <span className="reticle">
                  <select value={dest} onChange={(e) => pick(e.target.value)}>
                    {[...parents, 'NAV-81', 'Child task'].map((x) => (
                      <option key={x}>{x}</option>
                    ))}
                  </select>
                </span>
              </label>
              {parents.includes(dest) ? (
                <>
                  <p><RecordText>Destination · {dest} / NAV-81</RecordText></p>
                  <Button
                    disabled={dest === parent}
                    onClick={() => {
                      move(dest)
                      say('Moved to ' + dest + ' / NAV-81. ' + counts(dest))
                      show('')
                    }}
                  >
                    Confirm move
                  </Button>
                </>
              ) : (
                <p role="alert">Circular link · Choose a different parent</p>
              )}
            </>
          ) : (
            <Work record={records[7]} />
          )}
        </Sheet>
      )}
    </Screen>
  )
}

export const AssignWork = () => <Plan />
export const UnassignedBacklog = () => <Plan initialParent="Backlog" />
export const Ancestors = () => <Plan initialSheet="Ancestors" />
export const MovePreview = () => <Plan initialSheet="Move" />
export const CircularLink = () => (
  <Plan initialSheet="Move" initialDest="Child task" />
)
export const UnfinishedChildren = () => (
  <Plan initialMsg="Finish first · Verify polar replay" />
)
export const Completed = () => <Plan initialClosed />
export const ManyTasks = () => <Plan initialMany />
export const LinkedChecks = () => <Plan initialChecks />
