import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EstimateListRow } from './EstimateListRow'
import { EstimateDetail } from '../EstimateDetail/EstimateDetail'

export default {
  title: 'Platforms/Web/Views/Estimate/List row',
  component: EstimateListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="list-row" states={['Proposed', 'Replaced']}
    View={EstimateListRow} Detail={EstimateDetail} />
)
