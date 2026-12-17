import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { MetricDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Metric/Detail',
  component: MetricDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="metric" view="detail" View={MetricDetail} Detail={MetricDetail} />
)
