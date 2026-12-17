import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EstimateDetail } from './EstimateDetail'

export default {
  title: 'Platforms/Web/Views/Estimate/Detail',
  component: EstimateDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="detail" states={['Proposed', 'Replaced']}
    View={EstimateDetail} Detail={EstimateDetail} />
)
