import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { ProblemSessionPanelEntry } from './ProblemSessionPanelEntry'
import { ProblemDetail } from '../ProblemDetail/ProblemDetail'

export default {
  title: 'Platforms/Web/Views/Problem/Session panel entry',
  component: ProblemSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="problem" view="session-panel-entry" View={ProblemSessionPanelEntry} Detail={ProblemDetail} />
)
