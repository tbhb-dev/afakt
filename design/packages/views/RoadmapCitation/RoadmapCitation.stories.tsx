import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoadmapCitation } from './RoadmapCitation'
import { RoadmapDetail } from '../RoadmapDetail/RoadmapDetail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Citation',
  component: RoadmapCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="citation" View={RoadmapCitation} Detail={RoadmapDetail} />
)
