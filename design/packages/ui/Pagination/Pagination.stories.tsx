import React from 'react'
import { Pagination } from './Pagination'

export default { title: 'Components/Pagination', component: Pagination }

export const Default = () => {
  const [page, setPage] = React.useState(2)
  return <Pagination page={page} pages={4} onChange={setPage} />
}
