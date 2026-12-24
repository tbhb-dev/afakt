import React from 'react'
import './Link.css'

export function Link({ href, children, ...props }: Omit<React.ComponentProps<'a'>, 'className'> & {
  /** Where the link goes. */
  href: string
}) {
  return <a {...props} className="afakt-link" href={href}>{children}</a>
}
