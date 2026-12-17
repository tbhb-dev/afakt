import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoadmapDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Detail',
  component: RoadmapDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="detail" View={RoadmapDetail} Detail={RoadmapDetail} />
)
