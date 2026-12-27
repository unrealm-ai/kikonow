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

