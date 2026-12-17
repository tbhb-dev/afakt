import { images } from './sb-c44-promotion-path-in-deploy-screens'

export type ReleaseState = 'Typical' | 'Building' | 'Retry' | 'Failed' | 'Ready' | 'Empty'

const compose = 'sha256:69958d6e058dcf83a12db232abac85bfa7353f06b50be7116c2969d9efef4dd2'
const previousCompose = 'sha256:31c66ca778556bbe99334917f80655cf883b3f11b332e07312e7556e1facaca1'

export function componentReleases(state: ReleaseState) {
  return ['web', 'api'].map(name => {
    const { released, previous } = images.find(image => image.name === name)!
    const web = name === 'web'
    const rows = [
      { version: released.version, digest: released.digest, compose, at: '2026-12-14T13:00:00Z', env: 'dqt', stage: 'Passed',
        notes: web ? ['#842 Show the active deployment', '#845 Keep filters on reload'] : ['#843 Return the applied digest'] },
      { version: previous.version, digest: previous.digest, compose: previousCompose, at: '2026-12-11T16:35:00Z', env: 'prd', stage: 'Passed',
        notes: web ? ['#818 Add the Compose file for web'] : ['#816 Validate rollout targets'] },
    ]
    if (web) {
      rows.push({ version: 'v0.8.8', at: '2026-12-11T15:40:00Z', env: 'Not yet', stage: 'Legacy',
        digest: '', compose: '', notes: ['#815 Show the build queue'] })
      if (state !== 'Typical' && state !== 'Empty') {
        rows.unshift({ version: 'v0.9.1', at: '2026-12-14T13:19:00Z', env: 'Not yet', stage: state,
          digest: state === 'Building' ? '' : 'sha256:91c8a4be8c3321019cd97039820822f065598ddc1e0adebab129830d78dbac36',
          compose, notes: ['#849 Restore keyboard focus after a filter change'] })
      }
    }
    return { name, rows }
  })
}
