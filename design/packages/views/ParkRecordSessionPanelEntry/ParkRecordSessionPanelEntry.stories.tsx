import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ParkRecordSessionPanelEntry } from './ParkRecordSessionPanelEntry'
import { ParkRecordDetail } from '../ParkRecordDetail/ParkRecordDetail'

export default {
  title: 'Platforms/Web/Views/Park record/Session panel entry',
  component: ParkRecordSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="session-panel-entry" View={ParkRecordSessionPanelEntry} Detail={ParkRecordDetail} />
)
