import { RecordText } from '@afakt/ui'
import React, { useState } from 'react'
import { modes } from './sb-c08-patterns'
import { symptoms } from './sb-c08-patterns'
import { issue } from './sb-c08-patterns'
import { Button } from '@afakt/ui'
import { AlarmBadge } from '@afakt/ui'
import { Screen, Sheet, Count, Stamp, Work } from './InteractionPatterns'

export function Incidents({
  children,
  latched = false,
  returned = false,
}: {
  children?: React.ReactNode
  latched?: boolean
  returned?: boolean
}) {
  const [recognizedAt, recognize] = useState<number>()
  const ack = recognizedAt !== undefined
  const [paused, pause] = useState(false)
  const [reason, explain] = useState('')
  const [duration, choose] = useState(30)
  const [review, request] = useState(false)
  const [past, expire] = useState(false)
  const [seen, mark] = useState<number[]>([])
  const [silent, mute] = useState(false),
    [normal, recover] = useState(returned),
    [reset, clear] = useState(false)
  const [opened, open] = useState(-1),
    [confirm, ask] = useState(-1),
    [restored, restore] = useState<number[]>([]),
    [ready, verify] = useState(false)
  const active = !normal || (latched && !reset)
  const counts = Object.fromEntries(
    modes.map((m, i) => [m.replace(/^[Ⅱ⊘] /, ''), +!restored.includes(i)]),
  )
  counts.Shelved += Number(paused)
  const total = 2 - Number(paused) + Number(active) + restored.length
  const state =
    normal && !ack
      ? 'Returned to normal, unacknowledged'
      : normal
        ? reset
          ? 'Reset'
          : latched
            ? 'Latched · Acknowledged'
            : 'Cleared'
        : ack
          ? 'Active · Acknowledged'
          : 'Active · Unacknowledged'
  const causes = [
    'Checkpoint store offline',
    'Signing lease expiring',
    'Archive replica stale',
  ]
  const actions = [
    'Ada Chen · Switch to the standby now to prevent lost saves. 3 min left.',
    'Lee Park · Renew before builds stall. 28 min left.',
    'Ada Chen · Refresh the replica at review to prevent stale exports.',
  ]
  return (
    <Screen
      title={children ? 'Incident triage' : 'Active alarms'}
      scope="Active alarms"
      counts={{
        ['Active alarms · ' + (active ? '▲ P1 High' : '◆ P2 Medium')]: total,
        ...counts,
      }}
    >
      <div className="row">
        <a href="#causes">Active alarms</a>
        <Count label="Incidents" n={total} />
        {modes.map((m, i) => (
          <a href={'#rule' + i} key={m}>
            <Count
              label={m}
              n={+!restored.includes(i) + Number(!i && paused)}
            />
          </a>
        ))}
      </div>
      {children}
      <div id="causes" className="stack">
        {causes.map((cause, i) => (
          <section
            className={
              'cell ' + (i === 2 && paused ? 'paused' : i ? 'warn' : 'high')
            }
            key={cause}
          >
            {i === 2 && paused ? (
              <>
                <h2>Ⅱ Shelved · {cause}</h2>
                <p>
                  Ada Chen · {reason} · <Stamp /> to <Stamp m={duration} /> ·
                  Evaluation continues
                </p>
                <div className="row">
                  <Button onClick={() => request(true)}>End pause</Button>
                  <Button
                    onClick={() => {
                      pause(false)
                      expire(true)
                    }}
                  >
                    Advance to expiry
                  </Button>
                </div>
              </>
            ) : i || active ? (
              <AlarmBadge
                priority={(i + 1) as 1 | 2 | 3}
                acknowledged={i === 0 ? ack : seen.includes(i)}
                cause={cause}
                count={['Flight controls', 'Release', 'Storage'][i]}
              />
            ) : (
              <h2>{cause}</h2>
            )}
            <div className="row">
              <Count label="Affected" n={i ? 1 : 3} />
              Since <Stamp m={-8 + i} /> · Due <Stamp m={[3, 28, 90][i]} />
              {!i && state}
            </div>
            <p><RecordText>{!i && normal ? 'Standby writes verified.' : actions[i]}</RecordText></p>
            <div className="row">
              <Button onClick={() => open(i)}>Inspect {cause}</Button>
              {i === 2 && !paused && (
                <Button onClick={() => request(true)}>Shelve</Button>
              )}
              {i === 2 && past && (
                <p>
                  <RecordText>Restored after {reason} ·</RecordText> <Stamp m={duration} /> <RecordText>· Rechecked
                  at P3</RecordText>
                </p>
              )}
              {seen.includes(i) && (
                <p>
                  Ada Chen acknowledged <Stamp />
                </p>
              )}
              {!i && active && (
                <small>
                  Alarm flood · One phone alert sent across both loops
                </small>
              )}
            </div>
          </section>
        ))}
      </div>
      {review && (
        <Sheet
          title={
            paused
              ? 'Restore archive announcements?'
              : 'Shelve archive replica alarm?'
          }
          cancel="Cancel"
          close={() => request(false)}
        >
          <p>
            Storage maintainer verified. {paused
              ? 'The active alarm will return acknowledged without another announcement.'
              : 'Continue evaluating the replica while announcements pause.'}
          </p>
          {!paused && (
            <>
              <label>
                Reason
                <span className="reticle">
                  <input
                    value={reason}
                    onChange={(e) => explain(e.target.value)}
                  />
                </span>
              </label>
              <label>
                Pause for{' '}
                <span className="reticle">
                  <select
                    value={duration}
                    onChange={(e) => choose(Number(e.target.value))}
                  >
                    <option value={30}>30 minutes</option>
                    <option value={60}>1 hour</option>
                  </select>
                </span>
              </label>
              <p>
                Expires <Stamp m={duration} />
              </p>
            </>
          )}
          <Button
            disabled={!reason.trim()}
            onClick={() => {
              pause(!paused)
              expire(false)
              if (paused) {
                choose(1)
                if (!seen.includes(2)) mark([...seen, 2])
              }
              request(false)
            }}
          >
            {paused ? 'Confirm restoration' : 'Confirm pause'}
          </Button>
        </Sheet>
      )}
      {opened >= 0 && (
        <Sheet title={causes[opened]} close={() => open(-1)}>
          <p>
            <RecordText>{actions[opened]} Automatic retries exhausted after two attempts.</RecordText>
          </p>
          <details open>
            <summary>Response guidance and proof</summary>
            <p>
              {
                [
                  'Route writes to standby and verify the queue drains. Writer probe timed out.',
                  'Rotate the signing lease and verify a signed build. Lease check failed.',
                  'Copy the primary snapshot and compare checksums. Snapshot mismatch.',
                ][opened]
              }{' '}
              <Stamp date m={-8 + opened} />
            </p>
            {!opened && symptoms.map((s) => <p key={s}>{s}</p>)}
          </details>
          {opened > 0 && (
            <Button
              disabled={seen.includes(opened) || (opened === 2 && paused)}
              onClick={() => mark([...seen, opened])}
            >
              Acknowledge {causes[opened]}
            </Button>
          )}
          {!opened && (
            <>
              <div role="status">
                <RecordText>{state} · {silent || ack ? 'Silent' : 'Sound on'}</RecordText>
              </div>
              <div className="row">
                <Button disabled={ack || silent} onClick={() => mute(true)}>
                  Silence
                </Button>
                <Button
                  primary
                  disabled={ack}
                  onClick={() => recognize(normal ? 1 : -1)}
                >
                  Acknowledge checkpoint store outage
                </Button>
                <Button disabled={normal} onClick={() => recover(true)}>
                  Confirm standby recovery
                </Button>
              </div>
              {latched && (
                <>
                  <p>
                    {normal && ack
                      ? 'Reset eligible · Maintainer verified'
                      : 'Reset needs recovery and acknowledgement'}
                  </p>
                  <Button
                    disabled={!normal || !ack || reset}
                    onClick={() => clear(true)}
                  >
                    Reset latch
                  </Button>
                </>
              )}
              <p>
                Onset <Stamp m={-8} />
                {ack && (
                  <>
                    {' '}
                    · Ada acknowledged <Stamp m={recognizedAt} />
                  </>
                )}
                {normal && (
                  <>
                    {' '}
                    · Returned <Stamp /> <RecordText>· Duration 8 min</RecordText>
                  </>
                )}
                {reset && (
                  <>
                    {' '}
                    · Reset <Stamp m={2} />
                  </>
                )}
              </p>
              <Work
                record={{
                  ...issue,
                  state,
                  mark: active ? 'Alarm' : 'Routine',
                  values: { priority: 'P1', 'time left': '3 min' },
                }}
              />
            </>
          )}
        </Sheet>
      )}
      <h2>Rule coverage</h2>
      {modes.map((mode, i) => (
        <section
          key={mode}
          id={'rule' + i}
          className={'cell ' + (restored.includes(i) ? 'warn' : 'paused')}
        >
          <strong>
            <RecordText>{mode} · Relay {i + 1}</RecordText>
          </strong>
          <p>
            <RecordText>{
              [
                'Ada Chen · Noisy probe paused until',
                'Training mode · Test traffic withheld until exit',
                'Lee Park · Maintainer replacing disk',
                'Ada Chen · Duplicate rule, evaluation stopped',
              ][i]
            }{' '}</RecordText>
            {!i && <Stamp m={60} />} · From <Stamp m={-12} />
          </p>
          {restored.includes(i) ? (
            <>
              <p>
                Ada Chen restored <Stamp /> · Rechecked{i === 0 && ' · Acknowledged'}
              </p>
              <AlarmBadge
                priority={3}
                cause="Delayed probe · Inspect at review"
                acknowledged={i === 0}
                count={'Relay ' + (i + 1)}
              />
            </>
          ) : (
            <Button onClick={() => ask(i)}>
              {
                [
                  'End pause',
                  'Exit training mode',
                  'Restore service',
                  'Enable rule',
                ][i]
              }
            </Button>
          )}
        </section>
      ))}
      {confirm >= 0 && (
        <Sheet
          title={'Restore Relay ' + (confirm + 1) + '?'}
          cancel="Cancel"
          close={() => ask(-1)}
        >
          <p>
            Maintainer access confirmed. {confirm === 0
              ? 'Unshelve and acknowledge any active alarm without announcing it again.'
              : 'Recheck the current priority and announce outstanding conditions.'}
          </p>
          {confirm === 2 && (
            <label>
              <span className="reticle">
                <input
                  type="checkbox"
                  checked={ready}
                  onChange={(e) => verify(e.target.checked)}
                />
              </span>{' '}
              Readiness verified
            </label>
          )}
          <Button
            disabled={confirm === 2 && !ready}
            onClick={() => {
              restore([...restored, confirm])
              ask(-1)
            }}
          >
            Confirm restoration
          </Button>
        </Sheet>
      )}
    </Screen>
  )
}
