import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoadmapListRow } from './list-row'
import { RoadmapDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Roadmap/List row',
  component: RoadmapListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="list-row" View={RoadmapListRow} Detail={RoadmapDetail} />
)
