import React from 'react'
import { ChoreDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Chore/Detail',
  component: ChoreDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="detail" View={ChoreDetail} />
)
