import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { InitiativeCard } from './InitiativeCard'
import { InitiativeDetail } from '../InitiativeDetail/InitiativeDetail'

export default {
  title: 'Platforms/Web/Views/Initiative/Card',
  component: InitiativeCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="card" states={['Proposed', 'Achieved']}
    View={InitiativeCard} Detail={InitiativeDetail} />
)
