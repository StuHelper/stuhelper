import { readFileSync, writeFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'

export const tokenFiles = new Map()

const file = (path) => new URL(path, import.meta.url)
const { shared, light, dark, admin, $extensions } = JSON.parse(
  readFileSync(file('tokens.json'), 'utf8'),
)

const dimension = ({ value, unit }) => value + unit
const color = ({ components, alpha = 1 }) =>
  'rgba(' + [...components.map((n) => Math.round(n * 255)), alpha].join(', ') + ')'
const hexColor = ({ components, alpha = 1 }) => {
  const bytes = components.map((n) =>
    Math.round(n * 255)
      .toString(16)
      .padStart(2, '0'),
  )
  return alpha < 1
    ? color({ components, alpha })
    : '#' + bytes.join('')
}
const formats = {
  color,
  dimension,
  number: String,
  string: String,
  cubicBezier: (values) => 'cubic-bezier(' + values.join(', ') + ')',
  fontFamily: (names) => names.map((s) => (s.includes(' ') ? JSON.stringify(s) : s)).join(', '),
  shadow: (layers) =>
    layers
      .map(
        ({ inset, offsetX, offsetY, blur, spread, color: tint }) =>
          (inset ? 'inset ' : '') +
          [offsetX, offsetY, blur, spread].map(dimension).join(' ') +
          ' ' +
          color(tint),
      )
      .join(', ') || 'none',
}
const tsFormats = {
  ...formats,
  color: hexColor,
}
function variables(group) {
  return Object.entries(group)
    .map(([name, { $type, $value }]) => '  --' + name + ': ' + formats[$type]($value) + ';')
    .join('\n')
}
function toRecord(group) {
  return Object.fromEntries(
    Object.entries(group).map(([name, { $type, $value }]) => [name, tsFormats[$type]($value)]),
  )
}
function validateThemes(light, dark) {
  if (Object.keys(light).sort().join() !== Object.keys(dark).sort().join())
    throw new Error('Light and dark tokens must have the same keys')
  for (const [key, token] of Object.entries(light)) {
    if (token.$type !== dark[key].$type || !['color', 'shadow'].includes(token.$type))
      throw new Error('Incompatible theme token: ' + key)
  }
}
validateThemes(light, dark)
validateThemes(admin.light, admin.dark)
const css = {
  ...$extensions['org.stuhelper.css'],
  'glass-filter': `saturate(${shared['glass-saturation'].$value * 100}%) blur(${dimension(shared['glass-blur'].$value)})`,
}
const header = '/* Generated from tokens.json. */\n'
for (const [filename, wechat] of [
  ['tokens.gen.css', false],
  ['miniprogram.gen.wxss', true],
]) {
  const root = wechat ? 'page, .sh-page, .sh-tabbar' : ':root'
  const explicit = (mode) =>
    wechat
      ? `page.${mode}, .sh-page.${mode}, .sh-tabbar.${mode}`
      : root + '[data-theme="' + mode + '"]'
  const block = (selector, mode, group) =>
    selector + ' {\n  color-scheme: ' + mode + ';\n' + variables(group) + '\n}\n'
  const common =
    root +
    ' {\n' +
    variables(shared) +
    '\n' +
    Object.entries(css)
      .map(([key, value]) => `  --${key}: ${value};`)
      .join('\n') +
    '\n}\n'
  const system = '@media (prefers-color-scheme: dark) {\n' + block(root, 'dark', dark) + '}\n'
  tokenFiles.set(
    'src/' + filename,
    header +
      common +
      block(wechat ? root : root + ', ' + explicit('light'), 'light', light) +
      system +
      (wechat ? block(explicit('light'), 'light', light) : '') +
      block(explicit('dark'), 'dark', dark) +
      (wechat
        ? '.badge { --c-red: var(--badge-fill); }\n' +
          '.micro-tag.strong, .micro-tag.gold { --rating-gold: var(--rating-text); }\n'
        : ''),
  )
}

const adminFont = formats.fontFamily(shared.font.$value)
const adminEase = formats.cubicBezier(shared['ease-out'].$value)
tokenFiles.set(
  'src/admin.gen.css',
  header +
    ':root {\n' +
    variables(admin.shared) +
    '\n' +
    variables(admin.light) +
    '\n  --sh-font: ' +
    adminFont +
    ';\n  --sh-ease: ' +
    adminEase +
    ';\n}\n' +
    'html.dark, html[data-theme="dark"] {\n' +
    variables(admin.dark) +
    '\n}\n',
)

const tsHeader = '// Generated from tokens.json.\n'
tokenFiles.set(
  'src/tokens.gen.ts',
  tsHeader +
    `export const sharedTokens = ${JSON.stringify(toRecord(shared), null, 2)} as const\n` +
    `export const lightTokens = ${JSON.stringify(toRecord(light), null, 2)} as const\n` +
    `export const darkTokens = ${JSON.stringify(toRecord(dark), null, 2)} as const\n` +
    `export const adminTokens = ${JSON.stringify(
      {
        shared: toRecord(admin.shared),
        light: toRecord(admin.light),
        dark: toRecord(admin.dark),
      },
      null,
      2,
    )} as const\n`,
)

// Flutter uses logical pixels. CSS rem values are relative to a 16px root.
const pixels = ({value, unit}) => value * (unit === 'rem' ? 16 : 1)
const dartColor = ({components, alpha = 1}) =>
  'Color(0x' + [alpha, ...components].map(n => Math.round(n * 255).toString(16).padStart(2, '0')).join('') + ')'
const dartFormats = {
  color: dartColor,
  number: String,
  fontFamily: JSON.stringify,
  cubicBezier: values => 'Cubic(' + values.join(', ') + ')',
  shadow: layers => '<BoxShadow>[' + layers.map(v =>
    'BoxShadow(color: ' + dartColor(v.color) + ', offset: Offset(' + pixels(v.offsetX) + ', ' +
    pixels(v.offsetY) + '), blurRadius: ' + pixels(v.blur) + ', spreadRadius: ' + pixels(v.spread) + ')',
  ).join(', ') + ']',
}
const dartId = key => key.replace(/-(\w)/g, (_, c) => c.toUpperCase())
function dartTokens(name, tokens) {
  const lines = Object.entries(tokens).map(([key, {$type, $value}]) => {
    const id = dartId(key)
    const dimension = $type === 'dimension'
    return '  static const ' + (dimension ? 'double ' : '') + id + ' = ' +
      (dimension ? pixels($value) : dartFormats[$type]($value)) + ';'
  })
  return 'abstract final class Sh' + name + 'Tokens {\n' + lines.join('\n') + '\n}\n\n'
}
const fields = Object.entries(light).map(([key, { $type }]) => ({
  id: dartId(key),
  type: $type === 'color' ? 'Color' : 'List<BoxShadow>',
  lerp: $type === 'color' ? 'Color.lerp' : 'BoxShadow.lerpList',
}))
const lines = render => fields.map(render).join('\n')
const palette = mode => `  static const ${mode.toLowerCase()} = ShTokens(
${lines(({ id }) => `    ${id}: Sh${mode}Tokens.${id},`)}
  );`
const extension = `@immutable
class ShTokens extends ThemeExtension<ShTokens> {
  const ShTokens({
${lines(({ id }) => `    required this.${id},`)}
  });

${lines(({ id, type }) => `  final ${type} ${id};`)}

${palette('Light')}
${palette('Dark')}

  ({Color fg, Color bg}) avatarFor(String seed) {
    final slot = seed.runes.fold<int>(0, (h, r) => (h * 31 + r) & 0x7fffffff) % 6;
    return switch (slot) {
${Array.from({ length: 6 }, (_, i) => `      ${i === 5 ? '_' : i} => (fg: avatar${i+1}, bg: avatar${i+1}Bg),`).join('\n')}
    };
  }

  List<({Color fg, Color soft})> get coursePalette => [
${Array.from({ length: 8 }, (_, i) => `    (fg: course${i+1}, soft: course${i+1}Soft),`).join('\n')}
  ];

  @override
  ShTokens copyWith({
${lines(({ id, type }) => `    ${type}? ${id},`)}
  }) => ShTokens(
${lines(({ id }) => `    ${id}: ${id} ?? this.${id},`)}
  );

  @override
  ShTokens lerp(ThemeExtension<ShTokens>? other, double t) {
    if (other is! ShTokens || identical(this, other)) return this;
    return ShTokens(
${lines(({ id, lerp }) => `      ${id}: ${lerp}(${id}, other.${id}, t)!,`)}
    );
  }
}

extension ShTokensContext on BuildContext {
  ShTokens get tokens {
    final theme = Theme.of(this);
    return theme.extension<ShTokens>() ??
        (theme.brightness == Brightness.dark ? ShTokens.dark : ShTokens.light);
  }
}

`
export const dartTheme = tsHeader +
  "import 'package:material_ui/material_ui.dart';\n\n" +
  dartTokens('Shared', shared) + dartTokens('Light', light) + dartTokens('Dark', dark) + extension +
  `ThemeData buildTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final t = dark ? ShTokens.dark : ShTokens.light;
  final colors = ColorScheme(
    brightness: brightness,
    primary: t.buttonFill,
    onPrimary: t.onAccent,
    primaryContainer: t.accentSoft,
    onPrimaryContainer: t.accent,
    primaryFixed: t.buttonFill,
    primaryFixedDim: t.buttonFillHover,
    onPrimaryFixed: t.onAccent,
    onPrimaryFixedVariant: t.onAccent,
    secondary: t.accentFill,
    onSecondary: t.onAccentFill,
    secondaryContainer: t.surfaceSunken,
    onSecondaryContainer: t.label,
    secondaryFixed: t.surfaceSunken,
    secondaryFixedDim: t.surfaceTint,
    onSecondaryFixed: t.label,
    onSecondaryFixedVariant: t.label2,
    tertiary: t.ratingFill,
    onTertiary: t.onRating,
    tertiaryContainer: t.ratingSoft,
    onTertiaryContainer: t.ratingText,
    tertiaryFixed: t.ratingSoft,
    tertiaryFixedDim: t.warningSoft,
    onTertiaryFixed: t.ratingText,
    onTertiaryFixedVariant: t.warning,
    error: t.dangerFill,
    onError: t.onDanger,
    errorContainer: t.dangerSoft,
    onErrorContainer: t.danger,
    surface: t.surface,
    onSurface: t.label,
    onSurfaceVariant: t.label2,
    surfaceDim: t.surfaceSunken,
    surfaceBright: t.surfaceRaised,
    surfaceContainerLowest: t.bg,
    surfaceContainerLow: t.surfaceTint,
    surfaceContainer: t.surface,
    surfaceContainerHigh: t.surfaceSunken,
    surfaceContainerHighest: t.surfaceRaised,
    outline: t.separator,
    outlineVariant: t.borderSubtle,
    shadow: Colors.black,
    scrim: const Color(0x700F172A),
    inverseSurface: dark ? ShLightTokens.label : ShDarkTokens.surfaceRaised,
    onInverseSurface: dark ? ShLightTokens.surface : ShDarkTokens.label,
    inversePrimary: dark ? ShLightTokens.accent : ShDarkTokens.accent,
    surfaceTint: Colors.transparent,
  );
  final accent = t.accent;
  final accentSoft = t.accentSoft;
  final label = t.label;
  final secondary = t.label2;
  final surface = t.surface;
  final fill = t.fill;
  final separator = t.separator;
  final disabled = t.label2;
  TextStyle text(double size, {double height = ShSharedTokens.leadingSm,
      double trackingEm = 0, Color? color, FontWeight weight = FontWeight.w400,
      bool tabular = false}) => TextStyle(
    fontFamilyFallback: ShSharedTokens.font,
    fontSize: size,
    height: height,
    letterSpacing: size * trackingEm,
    fontWeight: weight,
    color: color ?? label,
    fontFeatures: tabular ? const [FontFeature.tabularFigures()] : null,
  );
  final headline = text(ShSharedTokens.textHeadline, height: ShSharedTokens.leadingHeadline,
      trackingEm: -.018, weight: FontWeight.w600);
  final title = text(ShSharedTokens.textTitle, height: ShSharedTokens.leadingTitle,
      trackingEm: -.010, weight: FontWeight.w500);
  final body = text(ShSharedTokens.textBody, height: ShSharedTokens.leadingBody);
  final small = text(ShSharedTokens.textSm, color: secondary);
  final chipLabel = text(
    ShSharedTokens.textSm,
    color: WidgetStateColor.resolveWith((states) {
      if (states.contains(WidgetState.disabled)) return disabled;
      return states.contains(WidgetState.selected) ? t.onChip : label;
    }),
  );
  const buttonShape = RoundedRectangleBorder(
    borderRadius: BorderRadius.all(Radius.circular(ShSharedTokens.radiusSm)),
  );
  final input = OutlineInputBorder(
    borderRadius: BorderRadius.circular(ShSharedTokens.radius),
    borderSide: BorderSide(color: t.borderSubtle, width: .5),
  );
  final errorBorder = input.copyWith(borderSide: BorderSide(color: colors.error));
  Color destinationColor(Set<WidgetState> states) {
    if (states.contains(WidgetState.disabled)) {
      return disabled;
    }
    return states.contains(WidgetState.selected) ? label : secondary;
  }

  final theme = ThemeData(
    colorScheme: colors,
    extensions: [t],
    fontFamilyFallback: ShSharedTokens.font,
    scaffoldBackgroundColor: t.bg,
    canvasColor: t.bg,
    textTheme: TextTheme(
      displaySmall: text(ShSharedTokens.textDisplay, height: ShSharedTokens.leadingDisplay,
          trackingEm: -.022, weight: FontWeight.w600, tabular: true),
      headlineMedium: headline,
      titleLarge: headline,
      titleMedium: title,
      bodyLarge: body,
      bodyMedium: body,
      bodySmall: small,
      labelSmall: text(ShSharedTokens.textXs, height: ShSharedTokens.leadingXs,
          trackingEm: .01, color: secondary),
    ),
    appBarTheme: AppBarThemeData(
      centerTitle: true,
      backgroundColor: surface,
      foregroundColor: label,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      scrolledUnderElevation: 0,
      titleTextStyle: title,
    ),
    navigationBarTheme: NavigationBarThemeData(
      height: ShSharedTokens.dockHeight,
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      indicatorColor: accentSoft,
      labelTextStyle: WidgetStateProperty.resolveWith(
        (states) => text(ShSharedTokens.textXs, color: destinationColor(states),
            weight: states.contains(WidgetState.selected) ? FontWeight.w500 : FontWeight.w400),
      ),
      iconTheme: WidgetStateProperty.resolveWith(
        (states) => IconThemeData(color: destinationColor(states)),
      ),
    ),
    tabBarTheme: TabBarThemeData(
      labelColor: label,
      unselectedLabelColor: secondary,
      labelStyle: body.copyWith(fontWeight: FontWeight.w500, color: label),
      unselectedLabelStyle: body.copyWith(color: secondary),
      indicatorColor: accent,
      indicatorSize: TabBarIndicatorSize.label,
      dividerColor: separator,
      dividerHeight: 0.5,
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: t.surfaceRaised,
      modalBackgroundColor: t.surfaceRaised,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      modalElevation: 0,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(18)),
      ),
    ),
    cardTheme: CardThemeData(
      color: surface,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(ShSharedTokens.radiusLg),
        side: BorderSide(color: t.borderSubtle, width: 0.5),
      ),
    ),
    chipTheme: ChipThemeData(
      shape: const StadiumBorder(),
      side: BorderSide.none,
      backgroundColor: fill,
      selectedColor: t.chipOn,
      secondarySelectedColor: t.chipOn,
      checkmarkColor: t.onChip,
      // RawChip otherwise uses selectedColor even when the chip is disabled.
      color: WidgetStateProperty.resolveWith((states) {
        if (states.contains(WidgetState.disabled)) return surface;
        return states.contains(WidgetState.selected) ? t.chipOn : fill;
      }),
      labelStyle: chipLabel,
      secondaryLabelStyle: chipLabel,
      labelPadding: const EdgeInsets.symmetric(horizontal: ShSharedTokens.spaceItem),
      padding: EdgeInsets.zero,
    ),
    inputDecorationTheme: InputDecorationThemeData(
      isDense: true,
      filled: true,
      floatingLabelBehavior: FloatingLabelBehavior.never,
      fillColor: t.surfaceSunken,
      contentPadding: const EdgeInsets.symmetric(
        horizontal: 13, vertical: 11,
      ),
      border: input,
      enabledBorder: input,
      focusedBorder: input.copyWith(borderSide: BorderSide(color: accent, width: 1.5)),
      errorBorder: errorBorder,
      focusedErrorBorder: errorBorder,
    ),
    dividerTheme: DividerThemeData(color: separator, thickness: 0.5, space: 1),
  );
  // A bare TextStyle replaces the button's platform font and label metrics.
  final buttonLabel = theme.typography.englishLike.labelLarge!
      .merge(theme.textTheme.labelLarge)
      .copyWith(fontWeight: FontWeight.w500);
  return theme.copyWith(
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        textStyle: buttonLabel,
        backgroundColor: colors.primary,
        foregroundColor: colors.onPrimary,
        minimumSize: const Size(ShSharedTokens.controlMain, ShSharedTokens.controlMain),
        shape: buttonShape,
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(textStyle: buttonLabel, foregroundColor: accent),
    ),
    elevatedButtonTheme: ElevatedButtonThemeData(
      style: ElevatedButton.styleFrom(textStyle: buttonLabel, shape: buttonShape),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        textStyle: buttonLabel,
        foregroundColor: accent,
        side: BorderSide(color: separator),
        minimumSize: const Size(ShSharedTokens.controlTouch, ShSharedTokens.controlTouch),
        shape: buttonShape,
      ),
    ),
  );
}
`

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const packageOnly = process.argv.includes('--package-only')
  if (!packageOnly) await import('./generate-icons.mjs')
  for (const [name, content] of tokenFiles) writeFileSync(file(name), content)
  if (!packageOnly) writeFileSync(file('../../apps/native/lib/theme/tokens.gen.dart'), dartTheme)
}
