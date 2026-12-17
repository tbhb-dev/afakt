import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { ImprovementCard } from './ImprovementCard'
import { ImprovementDetail } from '../ImprovementDetail/ImprovementDetail'

export default {
  title: 'Platforms/Web/Views/Improvement/Card',
  component: ImprovementCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="card" states={['Nominated', 'Verified']}
    View={ImprovementCard} Detail={ImprovementDetail} />
)
