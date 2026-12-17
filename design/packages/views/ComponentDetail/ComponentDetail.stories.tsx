import React from 'react'
import { ComponentDetail } from './ComponentDetail'
import { RecordExamplesRecordExamples as RecordExamples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Component/Detail',
  component: ComponentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="detail" View={ComponentDetail} />
)
