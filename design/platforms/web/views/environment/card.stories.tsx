import React from 'react'
import { EnvironmentCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Environment/Card',
  component: EnvironmentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="environment" layout="card" View={EnvironmentCard} />
)
