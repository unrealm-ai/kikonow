import type { GlobalThemeOverrides } from 'naive-ui';

// 主题覆盖：统一暖瓷白画布、暖石细边与 KIKO 品牌祖母绿交互主色
export const d2ThemeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: '#0A835C',
    primaryColorHover: '#086E4D',
    primaryColorPressed: '#065A3F',
    primaryColorSuppl: '#109A6D',
    textColorBase: '#181715',
    textColor1: '#181715',
    textColor2: '#54514C',
    textColor3: '#76716B',
    placeholderColor: '#A49E98',
    bodyColor: '#F6F6F3',
    cardColor: '#FFFFFF',
    modalColor: '#FFFFFF',
    popoverColor: '#FFFFFF',
    borderColor: '#E5E3DC',
    dividerColor: '#EFECE6',
    borderRadius: '10px',
    fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
  },
  Button: {
    borderRadiusTiny: '7px',
    borderRadiusSmall: '8px',
    borderRadiusMedium: '10px',
    borderRadiusLarge: '11px',
    color: '#FFFFFF',
    colorHover: '#FAF9F7',
    colorPressed: '#F2F1EC',
    colorFocus: '#FFFFFF',
    textColor: '#181715',
    textColorHover: '#181715',
    textColorPressed: '#181715',
    textColorFocus: '#181715',
    border: '1px solid rgba(24, 23, 21, 0.13)',
    borderHover: '1px solid rgba(24, 23, 21, 0.24)',
    borderPressed: '1px solid rgba(24, 23, 21, 0.30)',
    borderFocus: '1px solid rgba(10, 131, 92, 0.42)'
  },
  Input: {
    borderRadius: '9px',
    border: '1px solid #E5E3DC',
    borderHover: '1px solid #C8C4BA',
    borderFocus: '1px solid #0A835C',
    boxShadowFocus: '0 0 0 2.5px rgba(10, 131, 92, 0.18)',
    caretColor: '#0A835C'
  },
  Card: {
    borderRadius: '12px',
    borderColor: '#E5E3DC'
  },
  Drawer: {
    bodyPadding: '20px 24px',
    headerPadding: '16px 24px',
    borderColor: '#E5E3DC'
  },
  Modal: {
    borderRadius: '16px'
  },
  Popover: {
    borderRadius: '12px'
  },
  Tabs: {
    barColor: '#181715',
    tabTextColorLine: '#76716B',
    tabTextColorHoverLine: '#181715',
    tabTextColorActiveLine: '#181715',
    tabFontWeightActive: '600',
    tabTextColorSegment: '#54514C',
    tabTextColorActiveSegment: '#181715',
    colorSegment: '#F2F1EC'
  }
};

// 暗色主题覆盖：深曜石画布、暖石墨卡片、半透明极细描边与高对比度 KIKO 薄荷/祖母绿交互主色
export const d2DarkThemeOverrides: GlobalThemeOverrides = {
  common: {
    baseColor: '#06120E',
    primaryColor: '#2BCF99',
    primaryColorHover: '#4FE0B0',
    primaryColorPressed: '#22B988',
    primaryColorSuppl: '#1BA87B',
    infoColor: '#60A5FA',
    infoColorHover: '#93C5FD',
    infoColorPressed: '#3B82F6',
    infoColorSuppl: '#2563EB',
    successColor: '#34D399',
    successColorHover: '#6EE7B7',
    successColorPressed: '#10B981',
    successColorSuppl: '#059669',
    warningColor: '#FBBF24',
    warningColorHover: '#FCD34D',
    warningColorPressed: '#F59E0B',
    warningColorSuppl: '#D97706',
    errorColor: '#F87171',
    errorColorHover: '#FCA5A5',
    errorColorPressed: '#EF4444',
    errorColorSuppl: '#DC2626',
    textColorBase: '#F3F2EE',
    textColor1: '#F3F2EE',
    textColor2: '#A7A6A0',
    textColor3: '#8E8D86',
    placeholderColor: '#73726C',
    bodyColor: '#111113',
    cardColor: '#1A1A1E',
    tableColor: '#1A1A1E',
    tableHeaderColor: '#151518',
    modalColor: '#1F1F24',
    popoverColor: '#24242A',
    inputColor: '#151518',
    inputColorDisabled: 'rgba(255, 255, 255, 0.04)',
    actionColor: 'rgba(255, 255, 255, 0.045)',
    hoverColor: 'rgba(255, 255, 255, 0.07)',
    pressedColor: 'rgba(255, 255, 255, 0.05)',
    borderColor: 'rgba(255, 255, 255, 0.11)',
    dividerColor: 'rgba(255, 255, 255, 0.07)',
    borderRadius: '10px',
    fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
  },
  Button: {
    borderRadiusTiny: '7px',
    borderRadiusSmall: '8px',
    borderRadiusMedium: '10px',
    borderRadiusLarge: '11px',
    color: '#212126',
    colorHover: '#2A2A30',
    colorPressed: '#19191D',
    colorFocus: '#212126',
    textColor: '#F3F2EE',
    textColorHover: '#FFFFFF',
    textColorPressed: '#F3F2EE',
    textColorFocus: '#F3F2EE',
    border: '1px solid rgba(255, 255, 255, 0.12)',
    borderHover: '1px solid rgba(255, 255, 255, 0.22)',
    borderPressed: '1px solid rgba(255, 255, 255, 0.28)',
    borderFocus: '1px solid rgba(63, 217, 166, 0.55)',
    textColorPrimary: '#06120E',
    textColorHoverPrimary: '#06120E',
    textColorPressedPrimary: '#06120E',
    textColorFocusPrimary: '#06120E',
    textColorDisabledPrimary: 'rgba(6, 18, 14, 0.56)',
    textColorTextPrimary: '#3FD9A6',
    textColorTextHoverPrimary: '#5BE4B7',
    textColorTextPressedPrimary: '#2BCF99',
    textColorGhostPrimary: '#3FD9A6',
    textColorGhostHoverPrimary: '#5BE4B7',
    textColorGhostPressedPrimary: '#2BCF99'
  },
  Input: {
    borderRadius: '9px',
    color: '#151518',
    colorFocus: '#19191D',
    border: '1px solid rgba(255, 255, 255, 0.11)',
    borderHover: '1px solid rgba(255, 255, 255, 0.22)',
    borderFocus: '1px solid #3FD9A6',
    boxShadowFocus: '0 0 0 2.5px rgba(63, 217, 166, 0.22)',
    caretColor: '#3FD9A6'
  },
  Card: {
    borderRadius: '12px',
    color: '#1A1A1E',
    borderColor: 'rgba(255, 255, 255, 0.10)'
  },
  Drawer: {
    bodyPadding: '20px 24px',
    headerPadding: '16px 24px',
    color: '#1A1A1E',
    borderColor: 'rgba(255, 255, 255, 0.10)'
  },
  Modal: {
    borderRadius: '16px',
    color: '#1F1F24'
  },
  Popover: {
    borderRadius: '12px',
    color: '#24242A'
  },
  Tooltip: {
    color: '#26262D',
    textColor: '#F3F2EE'
  },
  Tabs: {
    barColor: '#F3F2EE',
    tabTextColorLine: '#8E8D86',
    tabTextColorHoverLine: '#F3F2EE',
    tabTextColorActiveLine: '#F3F2EE',
    tabFontWeightActive: '600',
    tabTextColorSegment: '#A7A6A0',
    tabTextColorActiveSegment: '#F3F2EE',
    colorSegment: '#222227'
  }
};
