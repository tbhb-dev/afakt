import React from 'react'
import { AccountListRow } from './AccountListRow'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Account/List row',
  component: AccountListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="list-row" View={AccountListRow} />
)
