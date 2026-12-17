import React from 'react'
import { Examples } from '../capability-examples'
import { EpicCard } from './card'
import { EpicDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Epic/Card',
  component: EpicCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="card" states={['Planned', 'Accepted']}
    View={EpicCard} Detail={EpicDetail} />
)
