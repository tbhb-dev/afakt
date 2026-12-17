import React from 'react'
import { AccountListRow } from './list-row'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Account/List row',
  component: AccountListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="list-row" View={AccountListRow} />
)
