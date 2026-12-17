import React from 'react'
import { ComponentDetail } from './detail'
import { RecordExamples } from '../record-examples'

export default {
  title: 'Platforms/Web/Views/Component/Detail',
  component: ComponentDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <RecordExamples object="component" layout="detail" View={ComponentDetail} />
)
