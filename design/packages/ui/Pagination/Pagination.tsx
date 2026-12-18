import React from 'react'
import './Pagination.css'

export function Pagination({ page, pages, onChange }: {
  page: number
  pages: number
  onChange: (page: number) => void
}) {
  return (
    <nav aria-label="Pagination" className="rx-row pagination">
      <button className="rx-control" type="button" disabled={page <= 1} onClick={() => onChange(page - 1)}>Previous</button>
      <span aria-live="polite">Page {page} of {pages}</span>
      <button className="rx-control" type="button" disabled={page >= pages} onClick={() => onChange(page + 1)}>Next</button>
    </nav>
  )
}
