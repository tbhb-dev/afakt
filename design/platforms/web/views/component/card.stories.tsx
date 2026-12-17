import React from 'react'
import { ComponentCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Component/Card',
  component: ComponentCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="card" View={ComponentCard} />
)
