import React from 'react'
import { CheckRunDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Check run/Detail',
  component: CheckRunDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="detail" View={CheckRunDetail} />
)
