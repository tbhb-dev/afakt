import React from 'react'
import { Examples } from '../capability-examples'
import { FeatureCard } from './card'
import { FeatureDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feature/Card',
  component: FeatureCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="card" states={['Proposed', 'Delivered']}
    View={FeatureCard} Detail={FeatureDetail} />
)
