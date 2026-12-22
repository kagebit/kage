import { defineConfig } from 'astro/config';
import obfuscate from './scripts/obfuscate.mjs';
import starlight from '@astrojs/starlight';
import { sidebar } from './src/docs-sidebar.mjs';

// SITE_URL=https://… at build time turns on canonical and hreflang links, absolute social image URLs and the
// sitemap. Unset until the domain is decided.
const site = process.env.SITE_URL || undefined;

export default defineConfig({
  site,
  // Never inline: the production CSP allows only same-origin scripts and styles (docs pages add
  // hashes for Starlight's few inline pieces after the build: scripts/docs-csp.mjs).
  build: { inlineStylesheets: 'never' },
  vite: { plugins: [obfuscate()], build: { assetsInlineLimit: 0, sourcemap: false } },
  integrations: [
    starlight({
      title: { en: 'kage docs', es: 'Docs de kage' },
      description: 'Documentation of kage, the Docker port guardian.',
      defaultLocale: 'root',
      locales: {
        root: { label: 'English', lang: 'en' },
        es: { label: 'Español', lang: 'es' },
      },
      // The kagebit horizontal logo (brand masters in src/assets/brand): seal red on stone, seal light on night.
      logo: { light: './src/assets/brand/horizontal-claro.svg', dark: './src/assets/brand/horizontal-oscuro.svg', alt: 'kagebit' },
      favicon: '/favicon.svg',
      // Fonts: the brand kit's Hanken Grotesk and JetBrains Mono in public/fonts (OFL-1.1), preloaded so the
      // first paint already uses them (a late swap shifted the first paragraph: CLS 0.23).
      head: [
        ...['hanken-grotesk-latin-400-normal', 'hanken-grotesk-latin-600-normal'].map((f) => ({
          tag: 'link',
          attrs: { rel: 'preload', href: `/fonts/${f}.woff2`, as: 'font', type: 'font/woff2', crossorigin: '' },
        })),
        { tag: 'link', attrs: { rel: 'icon', href: '/favicon.ico', sizes: '32x32' } },
        { tag: 'link', attrs: { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' } },
        { tag: 'meta', attrs: { property: 'og:image', content: site ? new URL('/social.png', site).href : '/social.png' } },
      ],
      customCss: ['./src/styles/docs.css'],
      components: {
        ThemeSelect: './src/components/docs/ThemeSelect.astro',
        Search: './src/components/docs/Search.astro', // accessible name = visible text (axe label-content-name-mismatch)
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
