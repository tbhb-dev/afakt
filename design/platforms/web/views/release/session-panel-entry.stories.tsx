import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ReleaseSessionPanelEntry } from './session-panel-entry'
import { ReleaseDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Release/Session panel entry',
  component: ReleaseSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="release" view="session-panel-entry" View={ReleaseSessionPanelEntry} Detail={ReleaseDetail} />
)
