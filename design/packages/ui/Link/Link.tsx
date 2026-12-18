import React from 'react'
import './Link.css'

export function Link({ href, children, ...props }: React.ComponentProps<'a'> & { href: string }) {
  return <a {...props} className="afakt-link" href={href}>{children}</a>
}
