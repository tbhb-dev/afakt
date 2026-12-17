import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EpicCard } from './EpicCard'
import { EpicDetail } from '../EpicDetail/EpicDetail'

export default {
  title: 'Platforms/Web/Views/Epic/Card',
  component: EpicCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="card" states={['Planned', 'Accepted']}
    View={EpicCard} Detail={EpicDetail} />
)
