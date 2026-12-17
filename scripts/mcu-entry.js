// Jotty dynamic color helper — bundled locally (no CDN / no runtime dependencies).
// Source: @material/material-color-utilities (Apache-2.0).
// Built with: npx esbuild mcu-entry.js --bundle --format=iife --global-name=JottyMCU --minify
import {
  Hct,
  argbFromHex,
  hexFromArgb,
  SchemeExpressive,
  TonalPalette,
} from '@material/material-color-utilities';

const SCHEME_KEYS = [
  'primary', 'onPrimary', 'primaryContainer', 'onPrimaryContainer',
  'secondary', 'onSecondary', 'secondaryContainer', 'onSecondaryContainer',
  'tertiary', 'onTertiary', 'tertiaryContainer', 'onTertiaryContainer',
  'error', 'onError', 'errorContainer', 'onErrorContainer',
  'surface', 'onSurface', 'surfaceVariant', 'onSurfaceVariant',
  'surfaceDim', 'surfaceBright',
  'surfaceContainerLowest', 'surfaceContainerLow', 'surfaceContainer',
  'surfaceContainerHigh', 'surfaceContainerHighest',
  'outline', 'outlineVariant',
  'inverseSurface', 'inverseOnSurface', 'inversePrimary',
  'shadow', 'scrim', 'surfaceTint',
];

// Fixed decorative title palettes (kept out of the user's seed scheme on purpose).
const TITLE_SEEDS = {
  rose: '#C2185B',
  amber: '#F9A825',
  emerald: '#2E7D32',
  sky: '#0277BD',
  violet: '#7B1FA2',
};

export function compute(seedHex, dark) {
  let argb;
  try {
    argb = argbFromHex(seedHex);
  } catch (e) {
    argb = argbFromHex('#6750A4');
  }
  const source = Hct.fromInt(argb);
  const scheme = new SchemeExpressive(source, !!dark, 0.0, '2025');
  const schemeOut = {};
  for (const k of SCHEME_KEYS) {
    schemeOut[k] = hexFromArgb(scheme[k]);
  }
  const titles = {
    // "auto" follows the scheme's tertiary container, per spec.
    auto: { bg: schemeOut.tertiaryContainer, fg: schemeOut.onTertiaryContainer },
    primary: { bg: schemeOut.primaryContainer, fg: schemeOut.onPrimaryContainer },
    secondary: { bg: schemeOut.secondaryContainer, fg: schemeOut.onSecondaryContainer },
    tertiary: { bg: schemeOut.tertiaryContainer, fg: schemeOut.onTertiaryContainer },
  };
  for (const [name, hex] of Object.entries(TITLE_SEEDS)) {
    const pal = TonalPalette.fromInt(argbFromHex(hex));
    titles[name] = dark
      ? { bg: hexFromArgb(pal.tone(30)), fg: hexFromArgb(pal.tone(90)) }
      : { bg: hexFromArgb(pal.tone(90)), fg: hexFromArgb(pal.tone(10)) };
  }
  return {
    seed: hexFromArgb(argb),
    dark: !!dark,
    scheme: schemeOut,
    titles,
    themeColor: schemeOut.surfaceContainer,
  };
}

export function normalizeHex(hex) {
  try {
    return hexFromArgb(argbFromHex(String(hex || '').trim()));
  } catch (e) {
    return '#6750A4';
  }
}

export function contrastOn(hex) {
  // Relative luminance based on/off choice (used for preview swatch text).
  const c = hexFromArgb(argbFromHex(hex));
  const r = ((c >> 16) & 255) / 255;
  const g = ((c >> 8) & 255) / 255;
  const b = (c & 255) / 255;
  const lin = (v) => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
  const l = 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  return l > 0.45 ? '#1C1B1F' : '#FFFFFF';
}
