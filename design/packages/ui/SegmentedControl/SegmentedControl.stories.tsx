import React from 'react'
import { SegmentedControl } from './SegmentedControl'

export default { title: 'Components/Segmented control', component: SegmentedControl }

export const Default = () => {
  const [view, setView] = React.useState('Split')
  return <SegmentedControl label="Diff view" options={['Split', 'Unified']} value={view} onChange={setView} />
}
