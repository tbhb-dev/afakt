import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EstimateCitation } from './EstimateCitation'
import { EstimateDetail } from '../EstimateDetail/EstimateDetail'

export default {
  title: 'Platforms/Web/Views/Estimate/Citation',
  component: EstimateCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="citation" states={['Proposed', 'Replaced']}
    View={EstimateCitation} Detail={EstimateDetail} />
)
