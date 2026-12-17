import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ReleaseSessionPanelEntry } from './ReleaseSessionPanelEntry'
import { ReleaseDetail } from '../ReleaseDetail/ReleaseDetail'

export default {
  title: 'Platforms/Web/Views/Release/Session panel entry',
  component: ReleaseSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="session-panel-entry" View={ReleaseSessionPanelEntry} Detail={ReleaseDetail} />
)
