import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { InitiativeCitation } from './InitiativeCitation'
import { InitiativeDetail } from '../InitiativeDetail/InitiativeDetail'

export default {
  title: 'Platforms/Web/Views/Initiative/Citation',
  component: InitiativeCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="citation" states={['Proposed', 'Achieved']}
    View={InitiativeCitation} Detail={InitiativeDetail} />
)
