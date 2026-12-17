import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MetricSessionPanelEntry } from './session-panel-entry'
import { MetricDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Metric/Session panel entry',
  component: MetricSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="session-panel-entry" View={MetricSessionPanelEntry} Detail={MetricDetail} />
)
