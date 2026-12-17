import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { InitiativeListRow } from './InitiativeListRow'
import { InitiativeDetail } from '../InitiativeDetail/InitiativeDetail'

export default {
  title: 'Platforms/Web/Views/Initiative/List row',
  component: InitiativeListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="list-row" states={['Proposed', 'Achieved']}
    View={InitiativeListRow} Detail={InitiativeDetail} />
)
