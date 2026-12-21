import { defineConfig } from 'astro/config';

export default defineConfig({
  site: 'https://vmx.aly.run',
  output: 'static',
  trailingSlash: 'always',
  i18n: {
    defaultLocale: 'en',
    locales: ['en', 'zh-cn', 'pt-br', 'ja'],
    routing: {
      prefixDefaultLocale: false,
    },
  },
});
