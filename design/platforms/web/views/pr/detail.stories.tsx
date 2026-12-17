import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { PRDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/PR/Detail',
  component: PRDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="pr" view="detail" View={PRDetail} Detail={PRDetail} />
)
