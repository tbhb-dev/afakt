import React from 'react'
import { DesignCard } from './card'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Design/Card',
  component: DesignCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="card" View={DesignCard} />
)
