import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoadmapCard } from './RoadmapCard'
import { RoadmapDetail } from '../RoadmapDetail/RoadmapDetail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Card',
  component: RoadmapCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="card" View={RoadmapCard} Detail={RoadmapDetail} />
)
