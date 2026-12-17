import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeatureCitation } from './FeatureCitation'
import { FeatureDetail } from '../FeatureDetail/FeatureDetail'

export default {
  title: 'Platforms/Web/Views/Feature/Citation',
  component: FeatureCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="citation" states={['Proposed', 'Delivered']}
    View={FeatureCitation} Detail={FeatureDetail} />
)
