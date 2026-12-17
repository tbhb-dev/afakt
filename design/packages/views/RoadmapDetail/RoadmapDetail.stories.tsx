import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoadmapDetail } from './RoadmapDetail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Detail',
  component: RoadmapDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="detail" View={RoadmapDetail} Detail={RoadmapDetail} />
)
