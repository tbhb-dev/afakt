import React from 'react'
import { DesignCard } from './DesignCard'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Design/Card',
  component: DesignCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="design" layout="card" View={DesignCard} />
)
