import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ParkRecordSessionPanelEntry } from './session-panel-entry'
import { ParkRecordDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Park record/Session panel entry',
  component: ParkRecordSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="session-panel-entry" View={ParkRecordSessionPanelEntry} Detail={ParkRecordDetail} />
)
