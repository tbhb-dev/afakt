import React from 'react'
import { Examples } from '../capability-examples'
import { EstimateCard } from './card'
import { EstimateDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Estimate/Card',
  component: EstimateCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="card" states={['Proposed', 'Replaced']}
    View={EstimateCard} Detail={EstimateDetail} />
)
