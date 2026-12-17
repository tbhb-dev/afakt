import React from 'react'
import { AccountDetail } from './detail'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Account/Detail',
  component: AccountDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="detail" View={AccountDetail} />
)
