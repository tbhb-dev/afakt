import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoleListRow } from './list-row'
import { RoleDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Role/List row',
  component: RoleListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="list-row" View={RoleListRow} Detail={RoleDetail} />
)
