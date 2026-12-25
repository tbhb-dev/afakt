export default {
  stories: ['../checks/**/*.stories.tsx'],
  viteFinal(config) {
    config.optimizeDeps ??= {}
    // Vite can't bundle this package's `?url` imports.
    config.optimizeDeps.exclude = [...(config.optimizeDeps.exclude ?? []), '@afakt/tokens']
    return config
  },
}
