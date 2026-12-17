import React from 'react'
import { Examples } from '../capability-examples'
import { ImprovementCard } from './card'
import { ImprovementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Improvement/Card',
  component: ImprovementCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="card" states={['Nominated', 'Verified']}
    View={ImprovementCard} Detail={ImprovementDetail} />
)
