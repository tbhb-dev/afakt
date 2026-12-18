import React from 'react'
import './Breadcrumbs.css'
import { Link } from '../Link'

type Crumb = { label: string; href: string }

export function Breadcrumbs({ path }: {
  path: [factory: Crumb, loop?: Crumb, item?: Crumb, evidence?: Crumb]
}) {
  return (
    <nav aria-label="Breadcrumb">
      <ol className="breadcrumbs rx-row">
        {path.map(({ label, href }, index) => (
          <li key={href}>
            {index > 0 && <span aria-hidden="true"> / </span>}
            {index === path.length - 1
              ? <span aria-current="page">{label}</span>
              : <Link href={href}>{label}</Link>}
          </li>
        ))}
      </ol>
    </nav>
  )
}
