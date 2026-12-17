import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { MetricSessionPanelEntry } from './MetricSessionPanelEntry'
import { MetricDetail } from '../MetricDetail/MetricDetail'

export default {
  title: 'Platforms/Web/Views/Metric/Session panel entry',
  component: MetricSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="session-panel-entry" View={MetricSessionPanelEntry} Detail={MetricDetail} />
)
