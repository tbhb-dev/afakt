import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoadmapSessionPanelEntry } from './session-panel-entry'
import { RoadmapDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Roadmap/Session panel entry',
  component: RoadmapSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="roadmap" view="session-panel-entry" View={RoadmapSessionPanelEntry} Detail={RoadmapDetail} />
)
