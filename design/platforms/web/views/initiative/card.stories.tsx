import React from 'react'
import { Examples } from '../capability-examples'
import { InitiativeCard } from './card'
import { InitiativeDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Initiative/Card',
  component: InitiativeCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="card" states={['Proposed', 'Achieved']}
    View={InitiativeCard} Detail={InitiativeDetail} />
)
