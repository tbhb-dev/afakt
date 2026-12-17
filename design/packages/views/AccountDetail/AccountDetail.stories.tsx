import React from 'react'
import { AccountDetail } from './AccountDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Account/Detail',
  component: AccountDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="detail" View={AccountDetail} />
)
