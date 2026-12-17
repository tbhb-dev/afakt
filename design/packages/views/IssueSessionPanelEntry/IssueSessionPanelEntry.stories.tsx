import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { IssueSessionPanelEntry } from './IssueSessionPanelEntry'
import { IssueDetail } from '../IssueDetail/IssueDetail'

export default {
  title: 'Platforms/Web/Views/Issue/Session panel entry',
  component: IssueSessionPanelEntry,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="session-panel-entry" View={IssueSessionPanelEntry} Detail={IssueDetail} />
)
