import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { IssueDetail } from './IssueDetail'

export default {
  title: 'Platforms/Web/Views/Issue/Detail',
  component: IssueDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="detail" View={IssueDetail} Detail={IssueDetail} />
)
