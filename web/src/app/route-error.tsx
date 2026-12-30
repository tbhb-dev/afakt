import { Link } from 'react-router'

export function RouteError() {
  return (
    <main>
      <h1>This page can’t be shown</h1>
      <p>
        Check the address, or <Link to="/">go to the start page</Link>.
      </p>
    </main>
  )
}
