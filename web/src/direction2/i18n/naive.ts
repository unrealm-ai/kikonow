import { computed, type ComputedRef } from 'vue';
import {
  arDZ,
  dateArDZ,
  dateEnUS,
  dateJaJP,
  dateKoKR,
  dateZhCN,
  dateZhTW,
  enUS,
  jaJP,
  koKR,
  zhCN,
  zhTW,
  unstableAlertRtl,
  unstableAvatarGroupRtl,
  unstableBadgeRtl,
  unstableButtonGroupRtl,
  unstableButtonRtl,
  unstableCardRtl,
  unstableCheckboxRtl,
  unstableCollapseRtl,
  unstableCollapseTransitionRtl,
  unstableDataTableRtl,
  unstableDialogRtl,
  unstableDrawerRtl,
  unstableDynamicInputRtl,
  unstableFlexRtl,
  unstableInputNumberRtl,
  unstableInputOtpRtl,
  unstableInputRtl,
  unstableListRtl,
  unstableMessageRtl,
  unstableNotificationRtl,
  unstablePageHeaderRtl,
  unstablePaginationRtl,
  unstablePopoverRtl,
  unstableRadioRtl,
  unstableRowRtl,
  unstableScrollbarRtl,
  unstableSelectRtl,
  unstableSpaceRtl,
  unstableStatisticRtl,
  unstableStepsRtl,
  unstableTableRtl,
  unstableTabsRtl,
  unstableTagRtl,
  unstableThingRtl,
  unstableTreeRtl,
  unstableTreeSelectRtl,
  unstableUploadsRtl,
  type ConfigProviderProps,
  type NDateLocale,
  type NLocale,
} from 'naive-ui';
import { currentLocale, isRtl, type LocaleCode } from './index';

const naiveLocaleMap: Record<string, { locale: NLocale; dateLocale: NDateLocale }> = {
  'zh-CN': { locale: zhCN, dateLocale: dateZhCN },
  'zh-TW': { locale: zhTW, dateLocale: dateZhTW },
  'en-US': { locale: enUS, dateLocale: dateEnUS },
  'ko-KR': { locale: koKR, dateLocale: dateKoKR },
  'ja-JP': { locale: jaJP, dateLocale: dateJaJP },
  'ar-SA': { locale: arDZ, dateLocale: dateArDZ },
};

type NaiveRtlStyles = NonNullable<ConfigProviderProps['rtl']>;

const EMPTY_RTL_STYLES: NaiveRtlStyles = [];

const NAIVE_RTL_STYLES: NaiveRtlStyles = [
  unstableAlertRtl,
  unstableAvatarGroupRtl,
  unstableBadgeRtl,
  unstableButtonGroupRtl,
  unstableButtonRtl,
  unstableCardRtl,
  unstableCheckboxRtl,
  unstableCollapseRtl,
  unstableCollapseTransitionRtl,
  unstableDataTableRtl,
  unstableDialogRtl,
  unstableDrawerRtl,
  unstableDynamicInputRtl,
  unstableFlexRtl,
  unstableInputNumberRtl,
  unstableInputOtpRtl,
  unstableInputRtl,
  unstableListRtl,
  unstableMessageRtl,
  unstableNotificationRtl,
  // Naive UI widens unstablePageHeaderRtl.name to string in its published .d.ts even though runtime name is 'PageHeader'.
  unstablePageHeaderRtl as NaiveRtlStyles[number],
  unstablePaginationRtl,
  unstablePopoverRtl,
  unstableRadioRtl,
  unstableRowRtl,
  unstableScrollbarRtl,
  unstableSelectRtl,
  unstableSpaceRtl,
  unstableStatisticRtl,
  unstableStepsRtl,
  unstableTableRtl,
  unstableTabsRtl,
  unstableTagRtl,
  unstableThingRtl,
  unstableTreeRtl,
  unstableTreeSelectRtl,
  unstableUploadsRtl,
];

export function registerNaiveLocale(
  code: LocaleCode,
  locale: NLocale,
  dateLocale: NDateLocale,
): void {
  naiveLocaleMap[code] = { locale, dateLocale };
}

export const naiveLocale: ComputedRef<NLocale> = computed(
  () => naiveLocaleMap[currentLocale.value]?.locale ?? enUS,
);

export const naiveDateLocale: ComputedRef<NDateLocale> = computed(
  () => naiveLocaleMap[currentLocale.value]?.dateLocale ?? dateEnUS,
);

export const naiveRtl: ComputedRef<NaiveRtlStyles> = computed(
  () => (isRtl.value ? NAIVE_RTL_STYLES : EMPTY_RTL_STYLES),
);
