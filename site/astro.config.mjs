import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import { sidebar } from './src/docs-sidebar.mjs';

export default defineConfig({
  // Never inline: the production CSP allows only same-origin scripts and styles (docs pages add
  // hashes for Starlight's few inline pieces after the build: scripts/docs-csp.mjs).
  build: { inlineStylesheets: 'never' },
  vite: { build: { assetsInlineLimit: 0 } },
  integrations: [
    starlight({
      title: { en: 'kage docs', es: 'Docs de kage' },
      description: 'Documentation of kage, the Docker port guardian.',
      defaultLocale: 'root',
      locales: {
        root: { label: 'English', lang: 'en' },
        es: { label: 'Español', lang: 'es' },
      },
      logo: { src: './src/assets/kage.svg', alt: 'Kage' },
      favicon: '/icon.svg',
      customCss: [
        '@fontsource/geist/400.css',
        '@fontsource/geist/600.css',
        '@fontsource/geist-mono/400.css',
        '@fontsource/space-grotesk/500.css',
        './src/styles/docs.css',
      ],
      components: {
        ThemeSelect: './src/components/docs/ThemeSelect.astro',
        Footer: './src/components/docs/Footer.astro',
      },
      sidebar,
      // Code blocks wear the brand: night/paper surfaces, long lines wrap instead of being clipped.
      expressiveCode: {
        themes: ['night-owl', 'github-light'],
        defaultProps: { wrap: true },
        styleOverrides: {
          borderRadius: '8px',
          borderColor: 'var(--sl-color-gray-5)',
          codeBackground: 'var(--kage-code-bg)',
          frames: {
            editorBackground: 'var(--kage-code-bg)',
            terminalBackground: 'var(--kage-code-bg)',
            terminalTitlebarBackground: 'var(--sl-color-gray-6)',
            terminalTitlebarBorderBottomColor: 'var(--sl-color-gray-5)',
            frameBoxShadowCssValue: 'none',
          },
        },
      },
      lastUpdated: false,
      pagination: true,
    }),
  ],
});
