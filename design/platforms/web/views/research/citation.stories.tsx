import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ResearchCitation } from './citation'
import { ResearchDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Research/Citation',
  component: ResearchCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="citation" View={ResearchCitation} Detail={ResearchDetail} />
)
