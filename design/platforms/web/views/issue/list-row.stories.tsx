import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { IssueListRow } from './list-row'
import { IssueDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Issue/List row',
  component: IssueListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="list-row" View={IssueListRow} Detail={IssueDetail} />
)
