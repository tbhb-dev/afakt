import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { FeatureListRow } from './FeatureListRow'
import { FeatureDetail } from '../FeatureDetail/FeatureDetail'

export default {
  title: 'Platforms/Web/Views/Feature/List row',
  component: FeatureListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="list-row" states={['Proposed', 'Delivered']}
    View={FeatureListRow} Detail={FeatureDetail} />
)
