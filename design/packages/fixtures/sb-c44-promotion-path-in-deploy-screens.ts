export type PromotionState = 'Typical' | 'Baking' | 'Stale' | 'Blocked' | 'Rollback' | 'Empty'

export const images = [
  { name: 'db',
    released: { version: 'v0.9.0', digest: 'sha256:6c5c1429a29b3ce0a00492ff42a9881d796c126c1b5c973f2d3540992c850d30', commit: '462ede8a536fb8aae731bb2f0ac589086a9f4785' },
    previous: { version: 'v0.8.9', digest: 'sha256:3236f2fa85de62d9be68de43419a2dcb4e65f364fcd4b4f16730fb2786742e74', commit: '85e693dff2b45fd3d38d61fa5765638164927806' },
  },
  { name: 'api',
    released: { version: 'v0.9.0', digest: 'sha256:d606a25c996b304d0924e4704c3d5b6f6cc3ef998ef829aa6cc487f3f510a9fc', commit: 'bbae93990a30d0208bcbc23c9915840484cfc260' },
    previous: { version: 'v0.8.9', digest: 'sha256:80aa32e32461519a4c5d3edfc4ee39ca149c7c9358664351c5d15678de713620', commit: 'e79d5fcc596c055a27b789a0e995943c725632fb' },
  },
  { name: 'frontend (bff-web)',
    released: { version: 'v0.9.0', digest: 'sha256:e1b41343f5df99359aef399d4bbb5ed4e99b9f243366910e62715c022e499472', commit: 'f73b2e3c02d14d0d52391b3d172e95f7b823ee9d' },
    previous: { version: 'v0.8.9', digest: 'sha256:6f6726aeba502c23ac700b288aa661f43373c371bbc3b5128002b9dac22cebf2', commit: 'cec742c1e82ea95ca6bb9fbcc1def82097e7bd4b' },
  },
  { name: 'web',
    released: { version: 'v0.9.0', digest: 'sha256:cb4e11874608786b5e956fc724642f407c881c718bfe5879e2c275b97b910a23', commit: '630bf6b326b8968a07265a4c9e8285b7876ae8d3' },
    previous: { version: 'v0.8.9', digest: 'sha256:bb0b5c7c7700d10590c8f64d38eb60839f499de9f9b6721b72f428a66c3271b2', commit: '11f1d1fac0282ab1e7c77d44d087a1ba5213849c' },
  },
  { name: 'events',
    released: { version: 'v0.9.0', digest: 'sha256:300a9b199ebdad6455dc4202fc9cc13faa31c9349f60d30b4bd918d97a28625e', commit: '8f39803d5cc8876bce401cee53e76018477ab163' },
    previous: { version: 'v0.8.9', digest: 'sha256:034c16e32cc92acfab07b95a459bbde27a06246c0f75312d3ff097da7092efc2', commit: '0c29590f53e29cdd214afd10e0f7fc0149a255e4' },
  },
  { name: 'workflows',
    released: { version: 'v0.9.0', digest: 'sha256:de19cc1ef80f5bb1d39bb0c4b08146f54caed2d9deb2e2206cf11f8937f33ca7', commit: '85d2cf3b481fc35d60191004f76ae27958331860' },
    previous: { version: 'v0.8.9', digest: 'sha256:0a9f4a45c8adb4f8319e3a142b772b1a3afe869cee174970fe93ac8653f766b1', commit: '7c9e9bdb0652090b506fd87df51679608da38e5a' },
  },
  { name: 'dispatcher',
    released: { version: 'v0.9.0', digest: 'sha256:cbf32b4b62b90322bcb43c55a8c4d20ddcb9c2c41a621c0662e99186ee1a82d8', commit: '72e3524785219fa6e13c71e66cc5442885bd252e' },
    previous: { version: 'v0.8.9', digest: 'sha256:a08a0383de426276afba981a91bbce20f56e0d91959e09a2f82430c3ed80c5c1', commit: '890fdc899b6e611d06de033f653f8deb0221aeaa' },
  },
  { name: 'github-metrics',
    released: { version: 'v0.9.0', digest: 'sha256:a7afe29c3f86bbdec9108347850fea076bdd70462c227b0fe48f578d1dcde582', commit: 'bdfb40b60a66e9d4e5b735efc4c3592fcc4cba36' },
    previous: { version: 'v0.8.9', digest: 'sha256:0f4ed90f81c458c3d7179e5869a338c6f37db8fdbb19593396c56e11b3fd2223', commit: '2f8a8bbc41bc12939b68359c6d7f9a8981ac0eba' },
  },
]

export function promotion(state: PromotionState) {
  const stale = state === 'Stale'
  const failed = state === 'Blocked'
  const rollback = state === 'Rollback'
  const waiting = stale || failed || state === 'Baking'
  const reason = stale ? 'Web is missing from the v0.9.0 rollout. The dqt lock still selects the Dec 11 build.'
    : failed ? 'The dqt API version check returned v0.8.9. Expected v0.9.0.'
    : state === 'Baking' ? '12 min left in the 30 min dqt bake.'
    : rollback ? 'The promoter restored the previous web digest after production errors.'
    : 'Both environments match the release.'
  const dqt = '2026-12-14T13:04:00Z'
  const prd = waiting ? '2026-12-11T16:38:00Z' : rollback ? '2026-12-14T13:54:00Z' : '2026-12-14T13:41:00Z'
  const steps = [
    ['Release v0.9.0', 'release-bot', '2026-12-14T13:00:00Z'],
    ['dqt signed', 'promoter', dqt],
    ['dqt applied', 'agent · dqt-01', '2026-12-14T13:08:00Z'],
    [failed || stale ? 'Bake blocked' : waiting ? 'Baking' : 'Bake passed', 'promoter',
      waiting ? '2026-12-14T13:10:00Z' : '2026-12-14T13:40:00Z'],
    ['prd signed', 'promoter', waiting ? '' : '2026-12-14T13:41:00Z'],
    ['prd applied', 'agent · prd-01', waiting ? '' : '2026-12-14T13:45:00Z'],
  ]
  if (rollback) steps.push(['prd re-signed', 'promoter', prd], ['Web restored', 'agent · prd-01', '2026-12-14T13:57:00Z'])

  const locks = ['dqt', 'prd'].map(env => {
    const live = env === 'prd'
    return {
      env, serial: live ? waiting ? 312 : rollback ? 314 : 313 : 487,
      signed: live ? prd : dqt,
      rows: images.map(({ name, released, previous }) => {
        const restored = live && rollback && name === 'web'
        const old = restored || (live ? waiting : stale && name === 'web')
        const locked = old ? previous : released
        const mismatch = !live && failed && name === 'api'
        return {
          name, released, locked, applied: locked.digest,
          status: restored ? 'Rolled back' : old ? live ? 'Awaiting promotion' : 'Stale · Dec 11' : '',
          mismatch, bake: mismatch ? 'Blocked' : !live && waiting && !old ? '12 min left' : 'Passed',
        }
      }),
    }
  })
  return { steps, locks, reason, blocked: stale || failed }
}
