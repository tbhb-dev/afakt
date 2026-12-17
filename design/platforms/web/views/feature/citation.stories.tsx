import React from 'react'
import { Examples } from '../capability-examples'
import { FeatureCitation } from './citation'
import { FeatureDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feature/Citation',
  component: FeatureCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="citation" states={['Proposed', 'Delivered']}
    View={FeatureCitation} Detail={FeatureDetail} />
)
