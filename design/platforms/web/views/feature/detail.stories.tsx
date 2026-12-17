import React from 'react'
import { Examples } from '../capability-examples'
import { FeatureDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Feature/Detail',
  component: FeatureDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="feature" view="detail" states={['Proposed', 'Delivered']}
    View={FeatureDetail} Detail={FeatureDetail} />
)
