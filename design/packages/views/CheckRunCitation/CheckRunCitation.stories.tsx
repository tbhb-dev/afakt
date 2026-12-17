import React from 'react'
import { CheckRunCitation } from './CheckRunCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Check run/Citation',
  component: CheckRunCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="citation" View={CheckRunCitation} />
)
