import React from 'react'
import { ChangeDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Change/Detail',
  component: ChangeDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="detail" View={ChangeDetail} />
)
