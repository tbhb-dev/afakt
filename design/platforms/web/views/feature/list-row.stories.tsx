import React from 'react'
import { Examples } from '../capability-examples'
import { FeatureListRow } from './list-row'
import { FeatureDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feature/List row',
  component: FeatureListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="list-row" states={['Proposed', 'Delivered']}
    View={FeatureListRow} Detail={FeatureDetail} />
)
