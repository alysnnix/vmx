import en from './en.json';
import zhCN from './zh-cn.json';
import ptBR from './pt-br.json';
import ja from './ja.json';

export const VERSION = '1.0.1';

export type Locale = 'en' | 'zh-cn' | 'pt-br' | 'ja';
export type PageRoute = 'home' | 'docs';

export interface LocaleMeta {
  code: Locale;
  htmlLang: string;
  ogLocale: string;
  shortLabel: string;
  label: string;
  path: string;
}

export const LOCALES: readonly LocaleMeta[] = [
  { code: 'en', htmlLang: 'en', ogLocale: 'en_US', shortLabel: 'EN', label: 'English', path: '/' },
  { code: 'zh-cn', htmlLang: 'zh-CN', ogLocale: 'zh_CN', shortLabel: '中文', label: '简体中文', path: '/zh-cn/' },
  { code: 'pt-br', htmlLang: 'pt-BR', ogLocale: 'pt_BR', shortLabel: 'PT', label: 'Portugues', path: '/pt-br/' },
  { code: 'ja', htmlLang: 'ja', ogLocale: 'ja_JP', shortLabel: '日本語', label: '日本語', path: '/ja/' },
] as const;

export type Dict = typeof en;

const DICTS: Record<Locale, Dict> = {
  en,
  'zh-cn': zhCN,
  'pt-br': ptBR,
  ja,
};

export function getDict(locale: Locale): Dict {
  return DICTS[locale] ?? en;
}

export function getLocaleMeta(locale: Locale): LocaleMeta {
  return LOCALES.find((l) => l.code === locale) ?? LOCALES[0];
}

export function localizedPath(locale: Locale, route: PageRoute): string {
  const base = getLocaleMeta(locale).path;
  if (route === 'docs') {
    return `${base}docs/`;
  }
  return base;
}
