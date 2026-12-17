import React from 'react'
import { AccountCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Account/Citation',
  component: AccountCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="citation" View={AccountCitation} />
)
