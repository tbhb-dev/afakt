import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { IssueDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Issue/Detail',
  component: IssueDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="detail" View={IssueDetail} Detail={IssueDetail} />
)
