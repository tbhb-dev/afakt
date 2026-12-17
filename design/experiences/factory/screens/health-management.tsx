import { RecordText } from '../../../_lib/record-text'
import React, { useEffect, useState } from 'react'
import { AppShell } from '../../../platforms/web/app-shell'
import { NativeScreens } from '../../shared/native-screens'
import { Button } from '../../../components/button'
import { StatusChip } from '../../../components/status-chip'
import { Time } from '../../../_lib/time'
import { disk, history } from '../../../_lib/fixtures/sb-c50-health-management-operator-screens'
import '../../../_lib/disabled.css'
import '../../planning/screens/issue-detail.css'
import './evidence.css'
import './native-health.css'

type Platform = 'ios' | 'macos'
function path(platform?: Platform) {
  return '?viewMode=story&id=experiences-factory-screens-' + (platform ? platform + '-' : '') + 'health-management--'
}

export function Health({ platform, index = 3, shelved = false, children, navigation, active = index >= 3, events = history }: {
  navigation?: React.ReactNode
  active?: boolean
  events?: readonly { [K in keyof typeof history[number]]: K extends 'epoch' ? number : string }[]
  platform?: Platform
  index?: number
  shelved?: boolean
  children?: React.ReactNode
}) {
  const current = events[index]
  const counts = {
    'Active alarms': Number(active && !shelved),
    Shelved: Number(shelved),
    'Suppressed by design': 0,
    'Out of service': 0,
    Disabled: 0,
  }
  const record = (
    <article className="record factory-evidence">
      <div className="entry context">
        <span className="tbhbdev-label">Factory mode</span>
        <StatusChip state={current.mode === 'Nominal' || index < 3 ? 'Routine' : 'Watch'}>{current.mode}</StatusChip>
        <code>Epoch <RecordText>{current.epoch}</RecordText></code>
        <Time iso={current.at} date />
      </div>
      <div className="source">
        <div className="entry">
          <strong>{current.owner} · <RecordText>{current.cause}</RecordText></strong>
          <StatusChip state="Decision">{current.level}</StatusChip>
        </div>
        <RecordText>{current.effect}</RecordText>
      </div>
      {children ?? (
        <>
          <h1>Factory restrictions</h1>
          <div className="columns">
            <aside>
              <section>
                <h2>Evidence to leave {current.mode}</h2>
                <RecordText>{current.exit}</RecordText>
                {index === 5 && <p><Button disabled>Authorize fresh work</Button></p>}
              </section>
              <section>
                <h2>Receiver checks</h2>
                Apply the strictest factory, dependency or local mode at admission and commit.
                Release only the named cause at its exact epoch. Reject stale commands.
              </section>
            </aside>
            <div>
              <h2>Mode history</h2>
              {events.slice(0, index + 1).reverse().map(event => (
                <section key={event.epoch}>
                  <div className="entry">
                    <strong>{event.mode} · {event.owner}</strong>
                    <code>Epoch {event.epoch}</code>
                    <Time iso={event.at} />
                  </div>
                  {!navigation && event.cause === disk.trigger
                    ? <a href={path(platform) + 'alarm-detail'}><RecordText>{event.cause}</RecordText></a>
                    : <RecordText>{event.cause}</RecordText>}
                  {event !== current && <p className="context"><RecordText>{event.exit}</RecordText></p>}
                </section>
              ))}
            </div>
          </div>
        </>
      )}
    </article>
  )
  if (platform) return <div className="native-health">
    <div className="record factory-evidence">
      <div className="entry context">
        {Object.entries(counts)
          .filter(([label, count]) => platform !== 'ios' || label === 'Active alarms' || count > 0)
          .map(([label, count]) => (
            <span key={label}>{label} <code className="quantity" data-zero={!count}>{count}</code></span>
          ))}
      </div>
    </div>
    {record}
  </div>
  return <AppShell defaultCurrent="Active alarms" counts={counts} showHeading={false}>{navigation}{record}</AppShell>
}

export function Alarm({ initial = false, platform, navigation }: { initial?: boolean; platform?: Platform; navigation?: React.ReactNode }) {
  const [shelved, setShelved] = useState(initial)
  useEffect(() => {
    if (!shelved) return
    const duration = Date.parse(disk.expiry) - Date.parse(disk.observed)
    const timer = window.setTimeout(() => setShelved(false), duration)
    return () => window.clearTimeout(timer)
  }, [shelved])

  return (
    <Health platform={platform} shelved={shelved} navigation={navigation} index={navigation ? 2 : 3} active>
      <h1><RecordText>{disk.trigger}</RecordText></h1>
      <div className="entry">
        <StatusChip state={shelved ? 'Routine' : 'Watch'}>{shelved ? 'Shelved' : 'Active'}</StatusChip>
        <code>{disk.subject}</code>
        {navigation ? <span>{disk.fault} · <RecordText>{disk.occurrence}</RecordText></span>
          : <a href={path(platform) + 'fracas-record'}>{disk.fault} · <RecordText>{disk.occurrence}</RecordText></a>}
      </div>
      <div className="columns">
        <div>
          <section>
            <h2><RecordText>Disk life · 24 min left</RecordText></h2>
            <RecordText>Keep more than 30 min above the journal reserve. Use the shorter forecast for free bytes or free inodes.</RecordText>
            {disk.samples.map(sample => (
              <div className="entry" key={sample.iso}>
                <Time iso={sample.iso} />
                <code>{sample.life} min</code>
                <strong>{sample.life > 30 ? 'In range' : 'Outside range'}</strong>
              </div>
            ))}
          </section>
          <section>
            <h2><RecordText>Persistence filter · 2 of 3</RecordText></h2>
            <RecordText>Sample every minute. Count each source sequence once. A hard boundary or missing input trips on 1 of 1.</RecordText>
          </section>
          <section>
            <h2><RecordText>Detection targets · 30 days</RecordText></h2>
            <div className="entry"><code>Miss ≤ 1%</code><code>False alarm ≤ 2%</code></div>
            Late signals count as misses. Measure false trips against known good opportunities.
          </section>
        </div>
        <aside>
          <section>
            <h2>Coord · Before <Time iso={disk.deadline} /></h2>
            Reclaim only verified disposable copies. Keep the drain until the
            {' '}{navigation ? 'Degraded exit tests' : <a href={path(platform) + 'degraded'}>Degraded exit tests</a>} pass.
          </section>
          <section>
            <h2>Notifications</h2>
            Shelve to pause notifications during the drain. Detection and containment continue.
            <p role="status">{shelved ? 'Shelved by Alex until ' : 'Proposed expiry '}<Time iso={disk.expiry} /></p>
            <Button primary onClick={() => setShelved(!shelved)}>{shelved ? 'Unshelve' : 'Shelve'}</Button>
          </section>
        </aside>
      </div>
    </Health>
  )
}

export const Fracas = ({ platform, navigation, verification }: {
  platform?: Platform
  navigation?: React.ReactNode
  verification?: 'Pending' | 'Passed'
}) => (
  <Health platform={platform} navigation={navigation} active={!verification}>
    <h1>FRACAS · {disk.fault}</h1>
    <div className="entry">
      <StatusChip state={verification === 'Passed' ? 'Routine' : 'Watch'}>
        {verification ? 'Verification · ' + verification : 'Stuck correction'}
      </StatusChip>
      <code>{disk.occurrence}</code>
      <span>Generation <RecordText>{disk.generation}</RecordText> · Attempt <RecordText>{disk.attempt}</RecordText> · Degraded</span>
    </div>
    <div className="columns">
      <div>
        <section>
          <h2>Report · <RecordText>{disk.subject}</RecordText></h2>
          <div className="entry">
            Source <Time iso={disk.samples[2].iso} date />
            Observed <Time iso={disk.observed} date />
          </div>
          {navigation ? <span><RecordText>{disk.trigger}</RecordText> · Forecast samples</span>
            : <a href={path(platform) + 'alarm-detail'}><RecordText>{disk.trigger}</RecordText> · Forecast samples</a>}
          <p><RecordText>Disk life fell to 24 min against a required range above 30 min.
            The supervisor drained new builds to protect the journal. Coord must recover capacity
            before</RecordText> <Time iso={disk.deadline} />.</p>
        </section>
        <section>
          <h2>Analysis · Cache export</h2>
          Last good sample <Time iso={disk.samples[0].iso} />. First breach <Time iso={disk.samples[1].iso} />.
          The receiver journal confirms one export and one drain receipt. No duplicate write.
          <p>Replay at <code>{disk.heads[2]}</code> <RecordText>reproduced the drop with stable inode use.
            Excluding the staging copy alone restored 42 min of disk life.</RecordText></p>
          <strong>Route · Incident accepted the storage hazard. Intent reopened the existing Problem.</strong>
        </section>
        <section>
          <h2>Corrective action · Build</h2>
          Include staging bytes in the reserve check before export.
          The staging regression failed on <code>{disk.heads[2]}</code> and passed on <code>{disk.candidate}</code>.
          <p>Due <Time iso={disk.due} date />. Change owns rollout and can restore the retained pin while the drain stays in place.</p>
          <StatusChip state="Decision">Ask first</StatusChip> Widening the storage grant requires Alex approval for the exact plan and digest.
        </section>
      </div>
      <aside>
        {!verification && <section>
          <h2>Triage · Stuck correction</h2>
          PR · <RecordText>{disk.pr}</RecordText>
          <p>Build · Reserve check omits staged bytes on each head.</p>
          {disk.heads.map(head => <div className="entry" key={head}><code>{head}</code> Blocking finding</div>)}
          <div className="entry context">
            Occurrences <code className="quantity" data-zero="false">{disk.heads.length}</code>
            Distinct PRs <code className="quantity" data-zero="false">1</code>
          </div>
          Improvement requires three distinct matching PRs in seven days.
        </section>}
        {verification === 'Passed' ? <section>
          <h2>Verified correction</h2>
          Independent replay failed on <code>{disk.heads[2]}</code> and passed on <code>{disk.candidate}</code><RecordText>.
          At the same export volume, disk life stayed above 30 min for 12 hours with no missing samples.</RecordText>
          <p>Intent linked the fault node, detector, runbook and passing regression.</p>
        </section> : <section>
          <h2>Verification · Open</h2>
          Independent replay must fail before and pass after the fix. Field evidence at comparable export volume is pending.
          <p><RecordText>Incident needs 12 continuous quiet hours and Intent’s fault node, detector, runbook and passing regression.
            A new symptom resets the clock. Missing samples cannot establish quiet.</RecordText></p>
          Keep the correction open through the effectiveness check.
        </section>}
      </aside>
    </div>
  </Health>
)

export function NativeHealth({ phone, large, index = 3, start = 'Factory mode', shelved }: {
  phone?: boolean
  large?: boolean
  index?: number
  start?: 'Factory mode' | 'Alarm detail' | 'FRACAS record'
  shelved?: boolean
}) {
  const platform = phone ? 'ios' : 'macos'
  const current = history[index]
  return <NativeScreens layer="Factory" start={start} phone={phone} large={large}
    screens={{
      'Factory mode': {
        content: <Health platform={platform} index={index} />,
        inspector: <>
          <h2>{current.mode} · Epoch <RecordText>{current.epoch}</RecordText></h2>
          <StatusChip state="Decision">{current.level}</StatusChip>
          <p>{current.owner} · <RecordText>{current.cause}</RecordText></p>
          <RecordText>{current.exit}</RecordText>
        </>,
      },
      'Alarm detail': {
        content: <Alarm platform={platform} initial={shelved} />,
        inspector: <>
          <h2><RecordText>{disk.subject}</RecordText></h2>
          <p><RecordText>{disk.trigger}</RecordText> · <RecordText>{disk.occurrence}</RecordText></p>
          Coord must recover capacity before <Time iso={disk.deadline} />.
        </>,
      },
      'FRACAS record': {
        content: <Fracas platform={platform} />,
        inspector: <>
          <h2><RecordText>{disk.occurrence}</RecordText></h2>
          <p><RecordText>{disk.pr}</RecordText></p>
          <code>{disk.candidate}</code> · Due <Time iso={disk.due} date />
          <p>Independent verification pending.</p>
        </>,
      },
    }} />
}
