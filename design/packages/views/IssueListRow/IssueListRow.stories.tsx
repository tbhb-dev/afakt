import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { IssueListRow } from './IssueListRow'
import { IssueDetail } from '../IssueDetail/IssueDetail'

export default {
  title: 'Platforms/Web/Views/Issue/List row',
  component: IssueListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="list-row" View={IssueListRow} Detail={IssueDetail} />
)
