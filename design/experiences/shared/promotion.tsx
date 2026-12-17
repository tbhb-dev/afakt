import { RecordText } from '../../_lib/record-text'
import React from 'react'
import { HashButton } from '../../components/button'
import { StatusChip } from '../../components/status-chip'
import { Time } from '../../_lib/time'
import { promotion, type PromotionState } from '../../_lib/fixtures/sb-c44-promotion-path-in-deploy-screens'
import '../../_lib/disabled.css'
import './promotion.css'

export function Promotion({ state, product = false, rollout = promotion(state) }: { state: PromotionState; product?: boolean; rollout?: ReturnType<typeof promotion> }) {
  const { steps, locks, reason, blocked } = rollout
  const status = blocked ? 'Blocked' : state === 'Typical' ? 'Promoted' : state
  return <div className="promotion">
    <div className="eyebrow">{product ? 'Products' : 'Platform'} / Factory</div>
    <h1>{product ? 'Environments and deployments' : 'Deployments'}</h1>
    {state === 'Empty' ? <p role="status">{product ? 'No environments yet. Add an environment to start deploying.' : 'No releases or signed environment locks yet.'}</p> : <>
      <div className="promotion-line">
        <StatusChip state={blocked || state === 'Rollback' ? 'Watch' : 'Routine'}><RecordText>{status}</RecordText></StatusChip>
        <strong><RecordText>{reason}</RecordText></strong>
      </div>
      <ol aria-label="Promotion timeline">
        {steps.map(([step, actor, at]) => <li key={step} data-blocked={step === 'Bake blocked'}>
          <strong><RecordText>{step}</RecordText></strong>
          <span><RecordText>{actor}</RecordText></span>
          {at ? <Time iso={at} /> : <span>Pending</span>}
          {step === 'Bake blocked' && <span>{state === 'Stale' ? 'Stale web lock' : 'API check failed'}</span>}
        </li>)}
      </ol>
      {(product && !blocked ? [...locks].reverse() : locks).map(({ env, serial, signed, rows }) =>
        <section key={env} aria-label={env + ' environment'}>
          <div className="promotion-line">
            <h2><a href={'/platform/environment/' + env}>{env}</a> · Lock <span className="record-id">#{serial}</span></h2>
            <span>Signed by promoter · <Time iso={signed} date /></span>
            <span>Deploy agent · <RecordText>{env + '-01'}</RecordText></span>
          </div>
          {rows.map(({ name, released, locked, applied, status, mismatch, bake }) =>
            <dl key={name} data-watch={mismatch || status.startsWith('Stale') || status === 'Rolled back'}>
              <div><dt>Component</dt><dd><strong>{name}</strong>{status && <small><RecordText>{status}</RecordText></small>}</dd></div>
              <div><dt>Release · <RecordText>{released.version}</RecordText></dt><dd>
                <HashButton label={name + ' released digest'} value={released.digest} />
              </dd></div>
              <div><dt>Lock digest</dt><dd><HashButton label={name + ' lock digest'} value={locked.digest} />
                {status && <small><RecordText>{locked.version}</RecordText></small>}</dd></div>
              <div><dt>Commit</dt><dd><HashButton label={name + ' commit'} value={locked.commit} /></dd></div>
              <div><dt>Applied digest</dt><dd><HashButton label={name + ' applied digest'} value={applied} /></dd></div>
              <div><dt>Version check</dt><dd><StatusChip state={mismatch ? 'Watch' : 'Ended'}>
                <RecordText>{mismatch ? 'Failed · v0.8.9' : 'Passed'}</RecordText>
              </StatusChip></dd></div>
              <div><dt>Bake</dt><dd><RecordText>{bake}</RecordText></dd></div>
            </dl>)}
        </section>)}
    </>}
  </div>
}
