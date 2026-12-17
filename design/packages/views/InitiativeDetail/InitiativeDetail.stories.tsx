import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { InitiativeDetail } from './InitiativeDetail'

export default {
  title: 'Platforms/Web/Views/Initiative/Detail',
  component: InitiativeDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="detail" states={['Proposed', 'Achieved']}
    View={InitiativeDetail} Detail={InitiativeDetail} />
)
