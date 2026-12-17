import remarkGfm from 'remark-gfm'

export default {
  framework: '@storybook/react-vite',
  storySorts: [
    {
      order: [
        'Introduction',
        'Foundation',
        ['Color', ['1 Scales', '2 Semantic roles']],
        'Components',
        'Patterns',
        'Data visualization',
        'Experiences',
        ['Experience layers', 'Products', 'Planning', 'Factory', 'Insights', 'Knowledge', 'Intent', 'Platform', 'Shared', 'Showcase'],
        'Platforms',
        ['Web', 'macOS', 'iOS'],
        'Content',
        '*',
      ],
    },
  ],
  stories: [
    '../docs/**/*.mdx',
    '../{packages,docs}/**/*.stories.tsx',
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
    config.resolve.alias = { ...config.resolve.alias, ...Object.fromEntries(["ui","views","fixtures","tokens"].map(name => ["@afakt/"+name, new URL("../packages/"+name+"/index.ts", import.meta.url).pathname])) }
    // Linked files (token JSON and diagrams) open as files, never as data: URLs, which browsers refuse to navigate to.
    config.build = { ...(config.build ?? {}), assetsInlineLimit: 0 }
    return config
  },
}
