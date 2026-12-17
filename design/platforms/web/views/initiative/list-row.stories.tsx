import React from 'react'
import { Examples } from '../capability-examples'
import { InitiativeListRow } from './list-row'
import { InitiativeDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Initiative/List row',
  component: InitiativeListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="list-row" states={['Proposed', 'Achieved']}
    View={InitiativeListRow} Detail={InitiativeDetail} />
)
