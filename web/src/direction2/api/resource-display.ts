import { currentLocale, t } from '../i18n';
import type { Plugin } from './capabilities';
import type { Item } from './resource-catalog';

export type SummaryLanguage = 'zh' | 'zh-TW' | 'en' | 'ja' | 'ar';

export const categories: Record<string, string> = {
  get office() { return t('resources.category.office'); },
  get market() { return t('resources.category.market'); },
  get dev() { return t('resources.category.dev'); },
  get research() { return t('resources.category.research'); },
  get sales() { return t('resources.category.sales'); },
  get editor() { return t('resources.category.editor'); },
};

export function resourceSummary(item: Item, language: SummaryLanguage) {
  if (language === 'zh-TW') return item.card?.summary_zh_tw || item.card?.summary_zh || item.description;
  if (language === 'ja') return item.card?.summary_ja || item.card?.summary_en || item.description;
  if (language === 'ar') return item.card?.summary_ar || item.card?.summary_en || item.description;
  return (language === 'en' ? item.card?.summary_en : item.card?.summary_zh) || item.description;
}

export function resourceHighlights(item: Item, language: SummaryLanguage) {
  if (language === 'zh-TW') return item.card?.highlights_zh_tw || item.card?.highlights || '';
  if (language === 'ja') return item.card?.highlights_ja || item.card?.highlights_en || item.card?.highlights || '';
  if (language === 'ar') return item.card?.highlights_ar || item.card?.highlights_en || item.card?.highlights || '';
  return (language === 'en' ? item.card?.highlights_en : item.card?.highlights) || item.card?.highlights || '';
}

export function pluginConnectionLabel(item: Plugin) {
  if (item.auth_type === 'none') return t('resources.connection.noAuth');
  if (item.cli) return t('resources.cli.dedicated');
  switch (item.shared_connection_state) {
    case 'connected': return t('resources.connection.sharedConnected');
    case 'missing': return t('resources.connection.sharedMissing');
    case 'revoked': return t('resources.connection.sharedRevoked');
    case 'unvalidated': return t('resources.connection.sharedUnvalidated');
    default: return t('resources.connection.authRequired');
  }
}

export function pluginAuthLabel(item: Plugin) {
  const fields = item.cli?.auth.fields;
  if (fields?.length) {
    const preferZh = currentLocale.value === 'zh-CN' || currentLocale.value === 'zh-TW';
    return fields.map(field => preferZh ? field.zh : field.en).join(' + ');
  }
  const labels = {
    none: t('resources.connection.noAuth'),
    bearer: 'Bearer Token',
    api_key: 'API Key',
    oauth: 'OAuth 2.0',
  };
  const methods = item.supported_auth_methods ?? [item.auth_type];
  return methods.map(method => method === 'bearer' && methods.length > 1 ? t('resources.auth.pat') : labels[method]).join(' / ');
}
