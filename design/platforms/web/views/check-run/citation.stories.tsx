import React from 'react'
import { CheckRunCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Check run/Citation',
  component: CheckRunCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="citation" View={CheckRunCitation} />
)
