import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { IssueCitation } from './citation'
import { IssueDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Issue/Citation',
  component: IssueCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="issue" view="citation" View={IssueCitation} Detail={IssueDetail} />
)
