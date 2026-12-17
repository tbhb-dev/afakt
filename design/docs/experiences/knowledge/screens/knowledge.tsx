import { RecordText } from '@afakt/ui'
import React, { useState, useRef } from 'react'
import { ScreenShell, useWorkspace } from '@afakt/fixtures'
import { Time } from '@afakt/ui'
import { Button } from '@afakt/ui'
import { Checkbox } from '@afakt/ui'
import { Disclosure } from '@afakt/ui'
import { StatusChip } from '@afakt/ui'
import { InteractionPatternsCount as Count } from '@afakt/fixtures'
import { DecisionCitation } from '@afakt/views'
import { StandardCitation } from '@afakt/views'
import { StandardCard } from '@afakt/views'
import { SbC19KnowledgeScreensChange as change, SbC19KnowledgeScreensStart as start, SbC19KnowledgeScreensSync as sync, SbC19KnowledgeScreensStandard as standard, SbC19KnowledgeScreensNewRule as newRule, SbC19KnowledgeScreensOldRule as oldRule, SbC19KnowledgeScreensQuestion as question, SbC19KnowledgeScreensSuccessor as successor, SbC19KnowledgeScreensRecords as records, SbC19KnowledgeScreensPaths as paths } from '@afakt/fixtures'
import './knowledge.css'

const tasks = {
  'Knowledge overview': 'Check which guidance applies and trace earlier decisions.',
  'Search and browse': 'Find a definition by domain or a rule by project.',
  'Reading a document': 'Verify the passage and its effective period.',
  Citations: 'Inspect the evidence behind a review finding.',
  'Decision records': 'Check the decider and the scope of a replacement.',
  'Graph exploration': 'Trace a shared dependency from review to incident.',
}
type Page = keyof typeof tasks
const pages = Object.keys(tasks) as Page[]
const labels = Object.fromEntries(pages.map(p => [p, p])) as Record<Page, string>
const subjects = ['collection', 'results', 'document', 'citation', 'decision', 'links']
type Props = { page: Page; state: string }
const Navigate = React.createContext<(id: string) => void>(() => {})
function Link({ to, children, label }: { to: string; children: React.ReactNode; label?: string }) {
  const open = React.useContext(Navigate)
  return <a href={'#'+encodeURIComponent(to)} aria-label={label} onClick={e => {
    e.preventDefault()
    open(to)
  }}>{children}</a>
}
export function Knowledge({ page, state }: Props) {
  const workspace = useWorkspace(page, labels)
  return <div className="knowledge-shell" onClickCapture={workspace.navigate}>
    <ScreenShell defaultCurrent={workspace.page} showHeading={false}>
      <div className="flow-demo knowledge">
        <div className="signal">Sky Route / Knowledge / {workspace.page}</div>
        <Surface key={workspace.page} page={workspace.page} state={workspace.page === page ? state : 'Typical'} />
      </div>
    </ScreenShell>
  </div>
}

function Surface({ page, state, id = '', back }: Props & { id?: string; back?: () => void }) {
  const area = useRef<HTMLDivElement>(null)
  React.useEffect(() => {
    if (!back) return
    const heading = area.current?.querySelector<HTMLElement>(id.startsWith('STD') ? '[data-passage]' : 'h1')
    if (heading) {
      heading.tabIndex = -1
      heading.focus()
    }
  }, [id])
  const [next, setNext] = useState('')
  const trigger = useRef<HTMLElement | null>(null)
  const [restored, restore] = useState(false)
  const busy = state === 'Busy'
  const empty = state === 'Empty'
  const locked = state === 'ReadOnly' || state === 'StaleData'
  const failed = state === 'Error' && !restored
  const loading = state === 'Loading'
  const denied = state === 'PermissionDenied'
  const subject = subjects[pages.indexOf(page)]
  const retry = () => {
    restore(true)
    requestAnimationFrame(() => {
      const target = area.current?.querySelector<HTMLElement>(citation ? '.rs-head a' : 'h1')
      if (target) {
        if (!citation) target.tabIndex = -1
        target.focus()
      }
    })
  }
  const partial = failed && (page === 'Search and browse' || page === 'Graph exploration')
  const citation = page === 'Citations'
  const result = records.find(r => r[0] === id)
  const destination = pages.includes(next as Page) ? next as Page :
    next.startsWith('DEC') ? 'Decision records' : 'Reading a document'
  return <>
    <div ref={area} hidden={!!next}>
      <Navigate.Provider value={target => {
        trigger.current = document.activeElement as HTMLElement
        setNext(target)
      }}>
        <div className="stack">
          {back && <div><Button onClick={back}>Back</Button></div>}
          {locked && <div className="cell" role="status">{state === 'ReadOnly' ? 'Read only · You can inspect sources. Editing requires owner access.' :
            <>Stale data · Last successful update <Time iso={sync} date /> · Verify current authority before reuse.</>}</div>}
          {citation && <>
            <h1>Store submission review</h1>
            <p className="muted"><RecordText>Mira Chen · release.yml · Line 38 ·</RecordText> <Time iso={start} date /></p>
            <p className="kn-prose">Hold distribution until a maintainer approves this candidate.</p>
          </>}
          {(denied || loading || failed) && <>
            {!citation && !partial && <h1 tabIndex={-1}>{page}</h1>}
            <section className="cell" role="status" aria-busy={loading}>
              {denied ? (citation ? 'Source unavailable' : subject[0].toUpperCase()+subject.slice(1)+' unavailable · Permission denied') :
                loading ? 'Loading '+subject : <>
                  Service unreachable · {partial ? 'Coverage incomplete. Showing available records.' : citation ? 'Citation failed to load. Retry available' : 'Cannot load '+subject+'.'}
                  <div><Button onClick={retry}>Retry</Button></div>
                </>}
            </section>
          </>}
          {restored && <span role="status">{citation ? 'Citation loaded' : 'Connection restored'}</span>}
          {!denied && !loading && (!failed || partial) && <>
            {page === 'Knowledge overview' && <>
              <h1>Knowledge</h1><p>{tasks[page]}</p>
              <div className="kn-grid">{pages.slice(1).map(p => <section className="cell" key={p}>
                <h2><Link to={p}>{p}</Link></h2>{tasks[p]}
              </section>)}</div>
              <h2>Recently cited</h2>
              {empty ? 'No recent citations' : <StandardCard record={{...standard, state: 'Retired'}} href="#standard"
                onOpen={e => { e.preventDefault(); trigger.current = e.currentTarget; setNext('STD-18 r4') }} />}
              {busy && <><Link to="Search and browse">Browse all sources</Link><DecisionSource current /></>}
            </>}
            {page === 'Search and browse' && <Search busy={busy} empty={empty} partial={partial} />}
            {page === 'Reading a document' && (result && !id.startsWith('STD') ?
              <article className="cell"><span className="signal"><RecordText>{result[2]}</RecordText> / <RecordText>{id}</RecordText></span><h1><RecordText>{result[1]}</RecordText></h1>
                <p><RecordText>{result[3]}</RecordText> · <RecordText>{result[5]}</RecordText> · <RecordText>{result[4]}</RecordText> · Validity unknown</p>
                <h2><RecordText>{result[6]}</RecordText></h2><p className="kn-prose"><RecordText>{result[7]}</RecordText></p>
                {id === 'MEM-42' && <p>Client assistant · Sponsored by Mira Chen · Captured <Time iso={sync} date /> <RecordText>· Retain through January 2027 ·</RecordText> <Link to="STD-18">Source</Link></p>}
              </article> : <Reader current={id === 'STD-18'} busy={busy} empty={empty} />)}
            {citation && <Citation busy={busy} empty={empty} />}
            {page === 'Decision records' && <Decision current={id === 'DEC-35'} busy={busy} empty={empty} locked={locked} />}
            {page === 'Graph exploration' && <Graph busy={busy} empty={empty} />}
          </>}
        </div>
      </Navigate.Provider>
    </div>
    {next && <Surface page={destination} id={next} state={locked ? state : 'Typical'} back={() => {
      setNext('')
      requestAnimationFrame(() => trigger.current?.focus())
    }} />}
  </>
}

type Density = { busy: boolean; empty: boolean }
function Citation({ busy, empty }: Density) {
  const open = React.useContext(Navigate)
  return <section className="cell" aria-label="Release checks">
    {empty ? <>Revision unknown · <Link to="STD-18">Open current text</Link></> : <>
      <StandardCitation record={standard} href="#required-reviewers" onOpen={e => { e.preventDefault(); open('STD-18 r4') }} />
      <div role="status"><Time iso={start} date /><br/>Active when cited<br/>Now retired</div>
      <Disclosure reason="Required reviewers" summary="Exact excerpt">
        <blockquote>{oldRule}</blockquote>
        <p>All channels · Establishes the approval needed before distribution.</p>
        <Link to="STD-18 r4" label="Open cited revision of Release checks">Open cited revision</Link>
      </Disclosure>
      <Link to="STD-18"><RecordText>Replacement · Release checks r5</RecordText></Link>
      {busy && <><p>Public distribution now needs a second reviewer.</p><DecisionSource current /></>}
    </>}
  </section>
}

function DecisionSource({ current }: { current: boolean }) {
  const updated = current ? change : start
  return <div className="stack">
    <DecisionCitation record={{kind: 'Decision', id: current ? 'DEC-35' : 'DEC-31', revision: 1,
      title: current ? successor : question, state: 'Decided', mark: 'Routine', updated,
      values: { 'decision time': updated, answer: current ? newRule : oldRule }, relation: 'Governs release checks', history: 'Recorded by Mira Chen'}} />
    <Link to={current ? 'DEC-35' : 'DEC-31'}><RecordText>Open cited decision · Revision 1</RecordText></Link>
  </div>
}

function Reader({ current, busy, empty }: Density & { current: boolean }) {
  const anchor = React.useId()
  const [selected, select] = useState<string[]>([])
  const [compare, show] = useState(false)
  const [all, setAll] = useState(false)
  return <>
    <span className="signal">Standard / <RecordText>STD-18</RecordText> / <RecordText>{current ? 'r5' : 'r4'}</RecordText></span>
    <h1>Release checks</h1>
    <div role="status" className="kn-row">
      <StatusChip state={current ? 'Routine' : 'Ended'}>{current ? 'Active' : 'Retired'}</StatusChip>
      Effective <Time iso={current ? change : start} date />
      {!current && <>until <Time iso={change} date /><Link to="STD-18" label="Open current revision of Release checks">Open current revision</Link></>}
    </div>
    <p className="muted">Last edited by {current ? 'Jo Ellis' : 'Mira Chen'} · <Time iso={current ? change : start} date /></p>
    <p>All release channels · Client team · <a href={'#'+anchor+'required'}><RecordText>Project guide §4</RecordText></a></p>
    <div className="kn-reader">
      <aside><details open={!window.matchMedia('(max-width: 46rem)').matches}><summary>Outline</summary>
        <div className="stack" role="navigation" aria-label="Sections"><a href={'#'+anchor+'required'}>Required reviewers</a><a href={'#'+anchor+'proof'}>Approval evidence</a></div>
      </details></aside>
      <article className="cell">
        <h2 data-passage id={anchor+'required'} tabIndex={-1}><a href={'#'+anchor+'required'} aria-label="Link to Required reviewers">Required reviewers</a></h2>
        <p className="kn-prose">{current ? newRule+' Private releases still require a maintainer.' : oldRule}</p>
        <DecisionSource current={current} />
        <h2 id={anchor+'proof'} tabIndex={-1}><a href={'#'+anchor+'proof'} aria-label="Link to Approval evidence">Approval evidence</a></h2>
        <p className="kn-prose">Attach the signed review to the build manifest. If the build changes, collect fresh approvals before publishing.</p>
      </article>
    </div>
    {['History','Backlinks','Cited by'].map((name,i) => <details className="cell" key={name} open={busy || empty}>
      <summary>{name}</summary>
      {empty ? ['No revision history','No incoming links','No citations for this revision'][i] :
        i === 0 ? <div className="stack">
          {['r4 · September 2 · Mira Chen','r5 · December 8 · Jo Ellis'].map(r =>
            <Checkbox key={r} checked={selected.includes(r)} onCheckedChange={v => {
              select(v ? [...selected,r] : selected.filter(x => x !== r)); show(false)
            }}><RecordText>{r}</RecordText></Checkbox>)}
          <div><Button disabled={selected.length !== 2} onClick={() => show(true)}>Compare</Button></div>
          {compare && <section role="status"><h2 tabIndex={-1} ref={el => { el?.focus() }}><RecordText>r4 to r5 · Required reviewers</RecordText></h2>
            <p>Removed · {oldRule}</p><p>Added · {newRule} Private releases still require a maintainer.</p></section>}
        </div> : i === 1 ? <p><Link to="GUIDE-8">Release recovery / Restore a build</Link> · Check the required reviewers before restoring distribution.</p> :
        <><Checkbox checked={all} onCheckedChange={v => setAll(!!v)}>All revisions</Checkbox>
          {current && !all ? 'No citations for this revision' : <Link to="Citations"><RecordText>Review · Store submission · r4 · Required reviewers</RecordText></Link>}</>}
    </details>)}
  </>
}

function Decision({ current, busy, empty, locked }: Density & { current: boolean; locked: boolean }) {
  const [editing, edit] = useState(false)
  const [saved, save] = useState('')
  const [saving, sending] = useState(false)
  const [unknown, setUnknown] = useState(busy)
  const replacement = useRef<HTMLDivElement>(null)
  const proposed = empty && !saved
  return <>
    <h1>{current ? successor : question}</h1>
    <section className="cell">
      <div role="status"><StatusChip state={proposed ? 'Decision' : 'Routine'}>{proposed ? 'Proposed' : 'Decided'}</StatusChip></div>
      {proposed ? <p>Keep maintainer approval or add a release lead. The client team recommends a second check for public builds. Jo Ellis can decide.</p> :
        <><p className="kn-prose" tabIndex={-1} ref={el => { if (saved) el?.focus() }}>{saved || (current ? newRule : oldRule)}</p>
          <p>Decided by Jo Ellis · <Time iso={saved ? sync : current ? change : start} date /> · Recorded by Mira Chen</p>
          <p>Effective from the decision time. {current ? 'A second review catches store metadata errors.' : 'A maintainer can verify the signed manifest.'} Revisit if signing moves to the store.</p></>}
      <div><Button disabled={locked || !proposed || editing} aria-describedby="reason" onClick={() => edit(true)}>Record answer</Button></div>
      <span className="muted" id="reason">{locked ? 'Requires a human decider with release access.' : !proposed ? 'Answer recorded. A revision requires a new ruling.' : 'Signed in as Jo Ellis · Release lead'}</span>
      {editing && <form className="stack" onSubmit={e => {
        e.preventDefault()
        const answer = String(new FormData(e.currentTarget).get('answer'))
        sending(true)
        setTimeout(() => { save(answer); edit(false); sending(false) }, 500)
      }}><label>Answer<textarea autoFocus required name="answer" className="rx-input" /></label>
        <Button disabled={saving}>Save answer</Button><span role="status">{saving && 'Saving answer'}</span></form>}
    </section>
    <div className="kn-grid">
      <section className="cell"><h2>Governs</h2>{empty ? 'No governed records listed' : <>
        <Link to={current ? 'STD-18' : 'STD-18 r4'}>Release checks · Required reviewers</Link>
        {current ? 'Public builds only. Private builds excluded.' : 'All builds until the public rule changed. Still active for private builds.'}</>}
      </section>
      <section className="cell"><h2>Cited by</h2>{empty || current ? 'No citations' : <Link to="Citations"><RecordText>Store submission review · r4</RecordText></Link>}</section>
      <section className="cell"><h2>Supersedes</h2>{current ? <Link to="DEC-31">Supersedes · {question} · Public builds</Link> : 'No earlier decisions replaced'}</section>
      <div ref={replacement} className="cell"><h2>Superseded by</h2>{empty || current ? 'No later decisions' : <>
        {unknown ? <><span role="status">Replacement unavailable · Current authority unknown for public builds</span><Button onClick={() => {
          setUnknown(false)
          requestAnimationFrame(() => replacement.current?.querySelector('a')?.focus())
        }}>Retry</Button></> :
          <Link to="DEC-35">Superseded by · {successor} · Public builds</Link>}
        <Time iso={change} date />
      </>}</div>
    </div>
    {busy && <section className="cell"><h2>History</h2><p>Jo Ellis confirmed maintainer approval · <Time iso={start} date /></p>
      <p>Public scope changed · <Time iso={change} date /></p></section>}
    {!empty && <Disclosure reason="Resolved work" summary="Release checklist · Closed">
      <p>Jo Ellis verified the signed review on the candidate manifest.</p>
    </Disclosure>}
  </>
}

function Filter({ label, options, value, set }: { label: string; options: string[]; value: string; set: (v:string) => void }) {
  return <label className="stack">{label}<select className="rx-input" value={value} onChange={e => set(e.target.value)}>
    {options.map(o => <option key={o}>{o}</option>)}
  </select></label>
}

function Search({ busy, empty, partial }: Density & { partial?: boolean }) {
  const [query, search] = useState(empty ? 'Nightly rollout' : busy ? '' : 'Release')
  const [titles, limit] = useState(false)
  const [filters, apply] = useState<Record<string,string>>({})
  const [wide, widen] = useState(false)
  const q = query.trim().toLowerCase()
  const fields = { Type: 2, Domain: 3, Source: 4, Status: 5 }
  const rank = (r:string[]) => r[0].toLowerCase() === q ? 0 : [r[1],r[8]].some(s => s?.toLowerCase().includes(q)) ? 1 :
    !titles && r.slice(6,8).join(' ').toLowerCase().includes(q) ? 2 : 3
  const results = records.filter(r => (!r[9] || filters.Scope === 'All projects') && (!partial || r[4] === 'Project guide') && rank(r)<3 && Object.entries(fields).every(([k,i]) => !filters[k] || filters[k] === r[i]))
    .sort((a,b) => rank(a)-rank(b) || a[1].localeCompare(b[1]))
  const glossary = filters.Type === 'Glossary'
  const letters = [...new Set(results.map(r => r[1][0]))]
  return <>
    <h1>Search and browse</h1>
    <section className="cell">
      <label>Search knowledge<input className="rx-input" type="search" value={query} onChange={e => search(e.target.value)} /></label>
      <div className="kn-grid">{Object.entries(fields).map(([key,i]) =>
        <Filter key={key} label={key} options={['All',...new Set(records.map(r => r[i]))]} value={filters[key] || 'All'}
          set={v => apply({...filters,[key]:v === 'All' ? '' : v})} />)}</div>
      <Checkbox checked={titles} onCheckedChange={v => limit(!!v)}>Titles only</Checkbox>
      <div><Button onClick={() => widen(!wide)}>Widen scope</Button></div>
      {wide && <Filter label="Scope" options={['Sky Route','All projects']} value={filters.Scope || 'Sky Route'} set={v => apply({...filters,Scope:v})} />}
      <div className="kn-row">{Object.entries(filters).map(([k,v]) => v && <Button key={k} onClick={() => apply({...filters,[k]:''})}>Remove {v}</Button>)}</div>
    </section>
    <div className="kn-row" role="status"><Count label="Results" n={results.length} />{filters.Scope || 'Sky Route'}</div>
    {!results.length && <><p>No matching sources</p><Button onClick={() => query ? search('') : apply({})}>{query ? 'Clear query' : 'Clear filters'}</Button></>}
    {glossary && <div role="navigation" className="kn-row" aria-label="Glossary letters">{letters.map(l => <a key={l} href={'#letter-'+l}>{l}</a>)}</div>}
    {[...results.filter(r => r[2] !== 'Agent memory'), ...results.filter(r => r[2] === 'Agent memory')].map(r => {
      const [id,title,type,domain,source,status,heading,excerpt,alias] = r
      const pos = excerpt.toLowerCase().indexOf(q)
      return <React.Fragment key={id}>
        {glossary && results.find(x => x[1][0] === title[0]) === r && <h2 id={'letter-'+title[0]} tabIndex={-1}><RecordText>{title[0]}</RecordText></h2>}
        {type === 'Agent memory' && <h2><RecordText>Agent memory · Sponsor Mira Chen · Retained through January 2027</RecordText></h2>}
        <article className="cell">
          <div className="signal">{type} / {domain} / {status}</div>
          <h2><Link to={id}><RecordText>{title}</RecordText></Link><RecordText>{alias && ' · '+alias}</RecordText></h2>
          <p><code>{id}</code> · <RecordText>{source}</RecordText> · {r[9] || 'Sky Route'}</p>
          <ul><li><Link to={id}><RecordText>{heading}</RecordText></Link></li></ul>
          <p aria-description={q ? 'Matched '+query : undefined}>{pos < 0 || !q ? excerpt :
            <>{excerpt.slice(0,pos)}<mark>{excerpt.slice(pos,pos+q.length)}</mark>{excerpt.slice(pos+q.length)}</>}</p>
        </article>
      </React.Fragment>
    })}
  </>
}

function Graph({ busy, empty }: Density) {
  const [depth, expand] = useState(busy ? paths.length : 1)
  const [branch, announce] = useState('')
  const [view, switchView] = useState('Context')
  const [direction, direct] = useState('Both')
  const [relation, filter] = useState('All')
  const [selected, inspect] = useState(-1)
  const [drawing, show] = useState(false)
  const [scale, zoom] = useState(1)
  const trigger = useRef<HTMLElement | null>(null)
  const visible = paths.map((_,i) => i).filter(i => !empty && i < depth &&
    (view === 'Context' || i === 1 || i === 2) &&
    (relation === 'All' || paths[i][1] === relation) &&
    (direction === 'Both' || direction === (i<2 ? 'Outgoing' : 'Incoming')))
  function evidence(i:number) {
    trigger.current = document.activeElement as HTMLElement
    inspect(i)
    requestAnimationFrame(() => document.getElementById('evidence')?.focus())
  }
  return <>
    <h1>Graph exploration</h1>
    <p>Trace the store review through release checks to the decision behind the recovery runbook.</p>
    <div className="kn-row">{['Knowledge','Context'].map(v => <Button key={v} aria-pressed={view === v}
      onClick={() => { switchView(v); if (v === 'Knowledge') expand(Math.max(2,depth)) }}>{v}</Button>)}</div>
    <div className="kn-grid">
      <Filter label="Relation" options={['All','cites','uses']} value={relation} set={filter} />
      <Filter label="Direction" options={['Both','Outgoing','Incoming']} value={direction} set={direct} />
    </div>
    <div className="kn-row" role="status">
      <Count label="Paths" n={visible.length} />{relation} · {direction}
      {branch}
      {visible.includes(selected) && ' · Selected '+paths[selected].slice(0,3).join(' ')}
    </div>
    {empty ? 'No links available' : !visible.length ? <>
      No matching paths<Button onClick={() => { filter('All'); direct('Both') }}>Clear filters</Button>
    </> : <div className="kn-grid">
      <section className="stack"><h2>Paths</h2>
        {visible.map(i => <article className="cell" key={i}>
          <strong><RecordText>{paths[i][0]}</RecordText></strong><span><RecordText>{paths[i][1]}</RecordText> → <RecordText>{paths[i][2]}</RecordText></span>
          <div><Button onClick={() => evidence(i)}>Inspect evidence</Button></div>
          {selected === i && <section className="stack"><h2 id="evidence" tabIndex={-1}>Evidence</h2>
            <RecordText>{paths[i][3]}</RecordText><Link to={['Citations','STD-18 r4','DEC-31','GUIDE-8'][i]}>Open source</Link>
            <Button onClick={() => { inspect(-1); trigger.current?.focus() }}>Close</Button>
          </section>}
          {i < (view === 'Knowledge' ? 2 : 3) && <Button aria-expanded={depth>i+1}
            onClick={() => {
              const closing = depth > i+1
              expand(closing ? i+1 : i+2)
              announce(paths[i][i<2 ? 2 : 0] + (closing ? ' closed' : ' opened'))
            }}>{depth>i+1 ? 'Collapse' : 'Expand'} {['standard','decision','runbook'][i]}</Button>}
        </article>)}
      </section>
      <div className="kn-phone"><Button aria-expanded={drawing} onClick={() => show(!drawing)}>{drawing ? 'Hide' : 'Show'} drawing</Button></div>
      <section className={'cell '+(drawing ? '' : 'kn-hide')}>
        <h2>Connections</h2>
        <div className="kn-row">
          <Button onClick={() => zoom(Math.min(1.5,scale+0.1))}>Zoom in</Button>
          <Button onClick={() => zoom(Math.max(0.8,scale-0.1))}>Zoom out</Button>
          <Button onClick={() => zoom(1)}>Fit selection</Button>
          <Button onClick={() => { zoom(1); announce(''); inspect(-1); expand(1); switchView('Context'); filter('All'); direct('Both') }}>Reset</Button>
        </div>
        <div className="kn-path stack" style={{fontSize: scale+'em'}}>
          {visible.map((i,j) => <React.Fragment key={i}>
            {visible[j-1] !== i-1 || j === 0 ? <strong>◇ {paths[i][i<2 ? 0 : 2]}</strong> : null}
            <div><Button aria-pressed={selected === i} onClick={() => evidence(i)}>{i<2 ? '↓' : '↑'} <RecordText>{paths[i][1]}</RecordText></Button></div>
            <strong>◇ {paths[i][i<2 ? 2 : 0]}</strong>
          </React.Fragment>)}
        </div>
      </section>
    </div>}
  </>
}
