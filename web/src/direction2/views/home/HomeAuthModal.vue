<script setup lang="ts">
import { computed, onUnmounted, watch } from 'vue';
import { NConfigProvider, darkTheme, type GlobalThemeOverrides } from 'naive-ui';
import AuthView from '../AuthView.vue';
import type { HomeTheme } from '../../api/home';
import type { AuthSessionResponse } from '../../types';
import { useI18n } from '../../i18n';
import { naiveLocale, naiveDateLocale, naiveRtl } from '../../i18n/naive';

const props = withDefaults(
  defineProps<{
    show: boolean;
    initialTab?: 'login' | 'register';
    theme?: HomeTheme;
    completing?: boolean;
  }>(),
  {
    initialTab: 'login',
    theme: 'light',
    completing: false,
  },
);

const emit = defineEmits<{
  (e: 'close'): void;
  (e: 'authenticated', session: AuthSessionResponse, entry?: 'registration'): void;
}>();

const { t } = useI18n();

const modalThemeOverrides = computed<GlobalThemeOverrides>(() => {
  const isDark = props.theme === 'dark';
  return {
    common: {
      primaryColor: isDark ? '#2bcf99' : '#0A835C',
      primaryColorHover: isDark ? '#4fe0b0' : '#086E4D',
      primaryColorPressed: isDark ? '#1fb482' : '#065A3F',
      primaryColorSuppl: '#2bcf99',
      borderRadius: '10px',
      fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
      ...(isDark
        ? {
            textColorBase: '#F4F6F5',
            textColor1: '#F4F6F5',
            textColor2: '#C5CECA',
            textColor3: '#8F9B95',
            placeholderColor: '#76827C',
            iconColor: '#9AA6A0',
            iconColorHover: '#DCE3E0',
            bodyColor: '#151716',
            cardColor: '#151716',
            modalColor: '#151716',
            popoverColor: '#1B1E1D',
            inputColor: '#1D201F',
            borderColor: 'rgba(255, 255, 255, 0.13)',
            dividerColor: 'rgba(255, 255, 255, 0.09)',
          }
        : {
            textColorBase: '#181715',
            textColor1: '#181715',
            textColor2: '#54514C',
            textColor3: '#76716B',
            placeholderColor: '#9E9992',
          }),
    },
    Form: {
      labelTextColor: isDark ? '#DCE3E0' : '#3B3A37',
      labelFontWeight: '500',
    },
    Divider: {
      color: isDark ? 'rgba(255, 255, 255, 0.10)' : '#EFECE6',
      textColor: isDark ? '#8F9B95' : '#76716B',
    },
    Checkbox: {
      textColor: isDark ? '#C5CECA' : '#54514C',
      border: isDark ? '1px solid rgba(255, 255, 255, 0.24)' : '1px solid #D3D0C8',
    },
    Button: {
      colorPrimary: '#2bcf99',
      colorHoverPrimary: '#36dca6',
      colorPressedPrimary: '#20b986',
      colorFocusPrimary: '#2bcf99',
      borderPrimary: '1px solid #2bcf99',
      borderHoverPrimary: '1px solid #36dca6',
      borderPressedPrimary: '1px solid #20b986',
      borderFocusPrimary: '1px solid #2bcf99',
      textColorPrimary: '#06120e',
      textColorHoverPrimary: '#06120e',
      textColorPressedPrimary: '#06120e',
      textColorFocusPrimary: '#06120e',
      fontWeightStrong: '700',
      borderRadiusLarge: '10px',
      ...(isDark
        ? {
            color: '#1d201f',
            colorHover: '#232826',
            colorPressed: '#181b1a',
            border: '1px solid rgba(255, 255, 255, 0.14)',
            borderHover: '1px solid rgba(43, 207, 153, 0.55)',
            borderFocus: '1px solid #2bcf99',
            textColor: '#e6ece9',
            textColorHover: '#2bcf99',
            textColorFocus: '#2bcf99',
          }
        : {
            borderHover: '1px solid #12a576',
            borderFocus: '1px solid #12a576',
            textColorHover: '#0b845e',
            textColorFocus: '#0b845e',
          }),
    },
    Input: {
      borderRadius: '10px',
      borderHover: isDark ? '1px solid rgba(43, 207, 153, 0.55)' : '1px solid #0A835C',
      borderFocus: isDark ? '1px solid #2bcf99' : '1px solid #0A835C',
      boxShadowFocus: isDark ? '0 0 0 3px rgba(43, 207, 153, 0.2)' : '0 0 0 3px rgba(43, 207, 153, 0.18)',
      caretColor: isDark ? '#2bcf99' : '#0A835C',
      ...(isDark
        ? {
            color: '#1D201F',
            colorFocus: '#222625',
            textColor: '#F4F6F5',
            placeholderColor: '#7A8680',
            border: '1px solid rgba(255, 255, 255, 0.13)',
          }
        : {}),
    },
    Tabs: {
      tabBorderRadius: '9px',
      tabFontWeightActive: '600',
      ...(isDark
        ? {
            colorSegment: '#222625',
            tabColorSegment: '#141615',
            tabTextColorSegment: '#a2aca8',
            tabTextColorActiveSegment: '#f4f6f5',
          }
        : {
            colorSegment: '#f1f2ee',
            tabColorSegment: '#ffffff',
            tabTextColorSegment: '#57534e',
            tabTextColorActiveSegment: '#0a0a0a',
          }),
    },
  };
});

function requestClose() {
  if (props.completing) return;
  emit('close');
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.show && !props.completing) {
    event.stopPropagation();
    emit('close');
  }
}

let savedBodyOverflow: string | null = null;
function lockBodyScroll(lock: boolean) {
  if (typeof document === 'undefined' || !document.body) return;
  if (lock) {
    if (savedBodyOverflow === null) {
      savedBodyOverflow = document.body.style.overflow;
      document.body.style.overflow = 'hidden';
    }
  } else if (savedBodyOverflow !== null) {
    document.body.style.overflow = savedBodyOverflow;
    savedBodyOverflow = null;
  }
}

watch(
  () => props.show,
  visible => {
    lockBodyScroll(visible);
    if (typeof window === 'undefined') return;
    if (visible) {
      window.addEventListener('keydown', handleKeydown, true);
    } else {
      window.removeEventListener('keydown', handleKeydown, true);
    }
  },
  { immediate: true },
);

onUnmounted(() => {
  lockBodyScroll(false);
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleKeydown, true);
  }
});
</script>

<template>
  <Teleport to="body">
    <div
      v-if="show"
      class="home-auth-modal-root"
      :class="{ 'is-dark': theme === 'dark' }"
      :data-theme="theme"
    >
      <div
        class="home-auth-modal-backdrop"
        :data-theme="theme"
        role="presentation"
        data-testid="home-auth-modal-backdrop"
        @click="requestClose"
      />
      <section
        class="home-auth-modal-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="t('home.authModal.aria')"
        data-testid="home-auth-modal"
      >
        <NConfigProvider
          :theme="theme === 'dark' ? darkTheme : null"
          :theme-overrides="modalThemeOverrides"
          :locale="naiveLocale"
          :date-locale="naiveDateLocale"
          :rtl="naiveRtl"
        >
          <AuthView
            :initial-tab="initialTab"
            modal
            :theme="theme"
            :busy="completing"
            @close="requestClose"
            @authenticated="(session, entry) => emit('authenticated', session, entry)"
          />
        </NConfigProvider>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.home-auth-modal-root {
  position: fixed;
  inset: 0;
  z-index: 2500;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px 16px;
}

.home-auth-modal-backdrop {
  position: absolute;
  inset: 0;
  background: rgba(15, 23, 20, 0.44);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  animation: home-auth-backdrop-in 180ms cubic-bezier(0.22, 1, 0.36, 1);
}

.home-auth-modal-root.is-dark .home-auth-modal-backdrop {
  background: rgba(0, 0, 0, 0.68);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
}

.home-auth-modal-dialog {
  position: relative;
  z-index: 1;
  width: min(444px, 100%);
  max-height: min(92vh, 780px);
  max-height: min(92dvh, 780px);
  overflow-y: auto;
  border-radius: 20px;
  background: #ffffff;
  border: 1px solid rgba(10, 10, 10, 0.08);
  box-shadow:
    0 24px 64px -12px rgba(24, 40, 32, 0.26),
    0 8px 24px -8px rgba(15, 23, 20, 0.14);
  animation: home-auth-dialog-in 220ms cubic-bezier(0.22, 1, 0.36, 1);
}

.home-auth-modal-root.is-dark .home-auth-modal-dialog {
  background: #151716;
  border-color: rgba(255, 255, 255, 0.12);
  box-shadow:
    0 32px 84px -16px rgba(0, 0, 0, 0.78),
    0 0 0 1px rgba(43, 207, 153, 0.10),
    inset 0 1px 0 rgba(255, 255, 255, 0.08);
}

@keyframes home-auth-backdrop-in {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

@keyframes home-auth-dialog-in {
  from {
    opacity: 0;
    transform: translateY(10px) scale(0.975);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@media (max-width: 560px) {
  .home-auth-modal-root {
    padding: 12px;
    align-items: flex-end;
  }

  .home-auth-modal-dialog {
    max-height: 92dvh;
    border-radius: 20px 20px 16px 16px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .home-auth-modal-backdrop,
  .home-auth-modal-dialog {
    animation: none;
  }
}
</style>
