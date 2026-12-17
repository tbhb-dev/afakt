import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoadmapCard } from './card'
import { RoadmapDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Card',
  component: RoadmapCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="card" View={RoadmapCard} Detail={RoadmapDetail} />
)
