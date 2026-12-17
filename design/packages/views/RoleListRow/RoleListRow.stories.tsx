import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoleListRow } from './RoleListRow'
import { RoleDetail } from '../RoleDetail/RoleDetail'

export default {
  title: 'Platforms/Web/Views/Role/List row',
  component: RoleListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="list-row" View={RoleListRow} Detail={RoleDetail} />
)
