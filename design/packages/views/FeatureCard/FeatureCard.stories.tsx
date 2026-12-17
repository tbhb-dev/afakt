import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeatureCard } from './FeatureCard'
import { FeatureDetail } from '../FeatureDetail/FeatureDetail'

export default {
  title: 'Platforms/Web/Views/Feature/Card',
  component: FeatureCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="card" states={['Proposed', 'Delivered']}
    View={FeatureCard} Detail={FeatureDetail} />
)
