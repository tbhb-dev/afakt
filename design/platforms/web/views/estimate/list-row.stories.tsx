import React from 'react'
import { Examples } from '../capability-examples'
import { EstimateListRow } from './list-row'
import { EstimateDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Estimate/List row',
  component: EstimateListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="list-row" states={['Proposed', 'Replaced']}
    View={EstimateListRow} Detail={EstimateDetail} />
)
