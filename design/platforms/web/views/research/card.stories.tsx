import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ResearchCard } from './card'
import { ResearchDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Research/Card',
  component: ResearchCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="card" View={ResearchCard} Detail={ResearchDetail} />
)
