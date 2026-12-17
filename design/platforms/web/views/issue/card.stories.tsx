import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { IssueCard } from './card'
import { IssueDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Issue/Card',
  component: IssueCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="card" View={IssueCard} Detail={IssueDetail} />
)
