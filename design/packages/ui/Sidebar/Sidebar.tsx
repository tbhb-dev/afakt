import React from 'react'
import '../Designed/Designed.css'
import { Tooltip } from '../Tooltip/Tooltip'
import './Sidebar.css'
const areas = [
  ['Products', 'Catalog', 'Releases'],
  ['Intent', 'New intent', 'Sessions'],
  ['Planning', 'Boards', 'Issues'],
  ['Factory', 'Overview', 'Active alarms', 'History'],
  ['Insights', 'Dashboards', 'Cost'],
  ['Knowledge', 'Standards', 'Glossary'],
  ['Platform', 'Hosts', 'Access'],
]
const icons = ['◈◇◩', '✎✐✉', '▦▤☑', '⚙◉▲◷', '▥▧$', '▣§¶', '▰▱⚿']
const key = 'sidebar:ada:sky-route'
function route() {
  return decodeURIComponent(location.hash.slice(1)).split('/')[0] || 'Overview'
}
export function Sidebar({ initialCompact }: { initialCompact?: boolean }) {
  const [compact, resize] = React.useState(() => {
    if (initialCompact !== undefined) return initialCompact
    try {
      return localStorage.getItem(key) === 'true'
    } catch {
      return false
    }
  })
  const [closed, close] = React.useState<string[]>([])
  const [page, set] = React.useState(route)
  const heading = React.useRef<HTMLHeadingElement>(null)
  const back = React.useRef(false)
  React.useEffect(() => {
    function navigate() {
      const target = route()
      close((old) =>
        old.filter((a) => !areas.find((row) => row[0] === a)?.includes(target)),
      )
      set(target)
      requestAnimationFrame(() => {
        if (back.current)
          document.querySelector<HTMLElement>('nav [aria-current]')?.focus()
        else heading.current?.focus()
        back.current = false
      })
    }
    window.addEventListener('hashchange', navigate)
    return () => window.removeEventListener('hashchange', navigate)
  }, [])
  return (
    <>
      <div className="row">
        <a
          href="#workspace"
          onClick={(e) => {
            e.preventDefault()
            heading.current?.focus()
          }}
        >
          Skip to content
        </a>
        <a href="#Overview">Factory</a>
        <a href="#Active%20alarms">Active alarms</a>
        <a href="#History">History</a>
        <span className="reticle">
          <button
            aria-controls="areas"
            onClick={() => {
              resize(!compact)
              if (initialCompact !== undefined) return
              try {
                localStorage.setItem(key, String(!compact))
              } catch {
                /* Keep this session's choice. */
              }
            }}
          >
            {compact ? 'Expand' : 'Collapse'} sidebar
          </button>
        </span>
      </div>
      <div className="factory-shell">
        <nav
          id="areas"
          aria-label="Factory areas"
          className={compact ? 'compact' : ''}
        >
          {['Task', 'System'].map((group) => (
            <React.Fragment key={group}>
              <strong id={group}>{group}</strong>
              <ul aria-labelledby={group}>
                {areas.map(([area, ...links], i) => {
                  if ((group === 'System') !== (area === 'Platform'))
                    return null
                  const open = !closed.includes(area)
                  return (
                    <li key={area}>
                      <span className="reticle">
                        <Tooltip text={area}>
                          <button
                            aria-label={area}
                            aria-controls={area}
                            aria-expanded={open}
                            className={
                              !open && links.includes(page) ? 'current' : ''
                            }
                            onClick={(e) => {
                              e.currentTarget.focus()
                              close(
                                open
                                  ? [...closed, area]
                                  : closed.filter((a) => a !== area),
                              )
                            }}
                          >
                            <b>{icons[i][0]}</b>
                            <span className="nav-label">{area}</span>
                            {open ? '⌄' : '›'}
                          </button>
                        </Tooltip>
                      </span>
                      <ul hidden={!open} id={area}>
                        {links.map((l, j) => (
                          <li key={l}>
                            <span className="reticle">
                              <Tooltip text={l}>
                                <a
                                  aria-label={l}
                                  aria-current={l === page ? 'page' : undefined}
                                  {...(l === 'Cost'
                                    ? {
                                        role: 'link',
                                        tabIndex: 0,
                                        'aria-disabled': true,
                                        'aria-describedby': 'outage',
                                      }
                                    : { href: '#' + encodeURIComponent(l) })}
                                >
                                  {icons[i][j + 1]}
                                  <span className="nav-label">{l}</span>
                                </a>
                              </Tooltip>
                            </span>
                            {l === 'Cost' && (
                              <small id="outage">Feed offline</small>
                            )}
                          </li>
                        ))}
                      </ul>
                    </li>
                  )
                })}
              </ul>
            </React.Fragment>
          ))}
        </nav>
        <main>
          <h2 ref={heading} id="workspace" tabIndex={-1}>
            {page}
          </h2>
          <p>Sky Route · Ada Chen</p>
          <span className="reticle">
            <button
              onClick={() => {
                back.current = true
                history.back()
              }}
            >
              Back
            </button>
          </span>
        </main>
      </div>
    </>
  )
}
