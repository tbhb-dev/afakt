import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ResearchSessionPanelEntry } from './ResearchSessionPanelEntry'
import { ResearchDetail } from '../ResearchDetail/ResearchDetail'

export default {
  title: 'Platforms/Web/Views/Research/Session panel entry',
  component: ResearchSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="research" view="session-panel-entry" View={ResearchSessionPanelEntry} Detail={ResearchDetail} />
)
