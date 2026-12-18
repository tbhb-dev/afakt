import React from 'react'
import { DataList } from './DataList'

export default { title: 'Components/Data list', component: DataList }

export const Default = () => (
  <DataList items={[{ label: 'Branch', value: 'main' }, { label: 'Duration', value: '4 minutes' }]} />
)
