import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EstimateCard } from './EstimateCard'
import { EstimateDetail } from '../EstimateDetail/EstimateDetail'

export default {
  title: 'Platforms/Web/Views/Estimate/Card',
  component: EstimateCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="card" states={['Proposed', 'Replaced']}
    View={EstimateCard} Detail={EstimateDetail} />
)
