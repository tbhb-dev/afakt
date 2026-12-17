import React from 'react'
import { Examples } from '../capability-examples'
import { EstimateCitation } from './citation'
import { EstimateDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Estimate/Citation',
  component: EstimateCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="estimate" view="citation" states={['Proposed', 'Replaced']}
    View={EstimateCitation} Detail={EstimateDetail} />
)
