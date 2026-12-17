import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoadmapListRow } from './RoadmapListRow'
import { RoadmapDetail } from '../RoadmapDetail/RoadmapDetail'

export default {
  title: 'Platforms/Web/Views/Roadmap/List row',
  component: RoadmapListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="list-row" View={RoadmapListRow} Detail={RoadmapDetail} />
)
