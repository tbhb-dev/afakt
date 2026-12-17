import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { ProblemSessionPanelEntry } from './session-panel-entry'
import { ProblemDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Problem/Session panel entry',
  component: ProblemSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="session-panel-entry" View={ProblemSessionPanelEntry} Detail={ProblemDetail} />
)
