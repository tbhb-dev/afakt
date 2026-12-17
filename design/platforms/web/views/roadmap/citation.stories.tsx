import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoadmapCitation } from './citation'
import { RoadmapDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Citation',
  component: RoadmapCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="citation" View={RoadmapCitation} Detail={RoadmapDetail} />
)
