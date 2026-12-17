import React from 'react'
import { CheckRunCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Check run/Card',
  component: CheckRunCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="card" View={CheckRunCard} />
)
