import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { IssueSessionPanelEntry } from './session-panel-entry'
import { IssueDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Issue/Session panel entry',
  component: IssueSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="session-panel-entry" View={IssueSessionPanelEntry} Detail={IssueDetail} />
)
