import remarkGfm from 'remark-gfm'

export default {
  framework: '@storybook/react-vite',
  storySorts: [
    {
      order: [
        'Introduction',
        'Components',
        'Patterns',
        '*',
      ],
    },
  ],
  // Readiness of a component, one per story file: draft, experimental, preview, stable or deprecated.
  // Story roles: example renders a docs-site example; test-case is a variant for tests only.
  tags: Object.fromEntries(['draft', 'experimental', 'preview', 'stable', 'deprecated', 'example', 'test-case'].map(tag => [tag, {}])),
  stories: [
    '../docs/**/*.mdx',
    // //design:stories_test runs the stories of this package.
    '../packages/ui/**/*.stories.tsx',
  ],
  addons: [
    {
      name: '@storybook/addon-docs',
      options: { mdxPluginOptions: { mdxCompileOptions: { remarkPlugins: [remarkGfm] } } },
    },
    '@storybook/addon-a11y',
  ],
  viteFinal(config) {
    config.resolve ??= {}
    config.resolve.alias = { ...config.resolve.alias, ...Object.fromEntries(["ui","fixtures","tokens"].map(name => ["@afakt/"+name, new URL("../packages/"+name+"/index.ts", import.meta.url).pathname])) }
    // Linked files (token JSON and diagrams) open as files, never as data: URLs, which browsers refuse to navigate to.
    config.build = { ...(config.build ?? {}), assetsInlineLimit: 0 }
    return config
  },
}
