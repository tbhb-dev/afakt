import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoadmapSessionPanelEntry } from './RoadmapSessionPanelEntry'
import { RoadmapDetail } from '../RoadmapDetail/RoadmapDetail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Session panel entry',
  component: RoadmapSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="session-panel-entry" View={RoadmapSessionPanelEntry} Detail={RoadmapDetail} />
)
