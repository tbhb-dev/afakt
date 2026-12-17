import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeatureDetail } from './FeatureDetail'

export default {
  title: 'Platforms/Web/Views/Feature/Detail',
  component: FeatureDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="detail" states={['Proposed', 'Delivered']}
    View={FeatureDetail} Detail={FeatureDetail} />
)
