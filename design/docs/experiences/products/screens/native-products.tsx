import { RecordText } from '@afakt/ui'
import React from 'react'
import { SbC44PromotionPathInDeployScreensPromotion as promotion, type SbC44PromotionPathInDeployScreensPromotionState as PromotionState } from '@afakt/fixtures'
import { SbC45ComponentReleasesComponentReleases as componentReleases, type SbC45ComponentReleasesReleaseState as ReleaseState } from '@afakt/fixtures'
import { Time } from '@afakt/ui'
import { NativeScreens } from '../../shared/native-screens'
import { Promotion } from '../../shared/promotion'
import { ComponentReleases } from './component-releases'
import './products.css'

export function NativeProducts({ deployments, releases, phone, large }: {
  deployments?: PromotionState
  releases?: ReleaseState
  phone?: boolean
  large?: boolean
}) {
  const rollout = deployments ?? 'Baking'
  const versions = releases ?? 'Typical'
  const { locks, reason } = promotion(rollout)
  const components = componentReleases(versions)
  return <NativeScreens layer="Products" phone={phone} large={large}
    start={!releases ? 'Environments and deployments' : 'Releases and versions'}
    screens={{
      'Environments and deployments': {
        content: <Promotion product state={rollout} />,
        inspector: rollout === 'Empty' ? <p>No signed locks yet.</p> : <>
          <h2>Signed locks</h2>
          {locks.map(lock => <div key={lock.env}>
            <code>{lock.env} · #{lock.serial}</code>
            <p><Time iso={lock.signed} date /></p>
          </div>)}
          <strong><RecordText>Required bake · 30 min</RecordText></strong>
          <p><RecordText>{reason}</RecordText></p>
        </>,
      },
      'Releases and versions': {
        content: <ComponentReleases state={versions} />,
        inspector: versions === 'Empty' ? <p>No deployed versions yet.</p> : <>
          <h2>Deployed versions</h2>
          {['dqt', 'prd'].map(env => <section key={env}>
            <strong>{env}</strong>
            {components.map(({ name, rows }) =>
              <p key={name}><code>factory/{name}/{rows.find(row => row.env === env)?.version}</code></p>)}
          </section>)}
        </>,
      },
    }} />
}
