import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:stuhelper_native/theme/app_theme.dart';

void _checkLabel(
  WidgetTester tester,
  String text,
  Color foreground,
  Color background,
) {
  final label = tester.widget<RichText>(find.text(text, findRichText: true));
  final style = label.text.style!;
  expect(style.color, foreground, reason: text);
  expect(style.fontFamilyFallback, ShSharedTokens.font, reason: text);
  final fg = Color.alphaBlend(style.color!, background).computeLuminance();
  final bg = background.computeLuminance();
  final contrast = (fg + .05) / (bg + .05);
  expect(
    contrast < 1 ? 1 / contrast : contrast,
    greaterThanOrEqualTo(4.5),
    reason: text,
  );
}

void main() {
  for (final theme in [lightTheme, darkTheme]) {
    testWidgets(
      'rendered ${theme.brightness.name} chip labels resolve both styles',
      (t) async {
        final dark = theme.brightness == Brightness.dark;
        final label = dark ? ShDarkTokens.label : ShLightTokens.label;
        final disabled = dark ? ShDarkTokens.label2 : ShLightTokens.label2;
        final selectedInk = dark ? ShDarkTokens.onChip : ShLightTokens.onChip;
        final cases = [
          for (final kind in ['raw', 'choice'])
            for (final selected in [false, true])
              for (final enabled in [true, false])
                ('$kind-$selected-$enabled', selected, enabled),
        ];
        await t.pumpWidget(
          MaterialApp(
            theme: theme,
            home: Scaffold(
              body: Column(
                children: [
                  for (final (name, selected, enabled) in cases)
                    if (name.startsWith('raw'))
                      RawChip(
                        label: Text(name),
                        selected: selected,
                        isEnabled: enabled,
                        onSelected: enabled ? (_) {} : null,
                      )
                    else
                      ChoiceChip(
                        label: Text(name),
                        selected: selected,
                        onSelected: enabled ? (_) {} : null,
                      ),
                ],
              ),
            ),
          ),
        );
        await t.pumpAndSettle();
        for (final (name, selected, enabled) in cases) {
          final chip = find.ancestor(
            of: find.text(name),
            matching: find.byType(RawChip),
          );
          final ink = t.widget<Ink>(
            find.descendant(of: chip, matching: find.byType(Ink)),
          );
          final material = t.widget<Material>(
            find.descendant(of: chip, matching: find.byType(Material)),
          );
          final fill = (ink.decoration! as ShapeDecoration).color!;
          final background = Color.alphaBlend(
            fill,
            material.color ?? theme.canvasColor,
          );
          _checkLabel(
            t,
            name,
            !enabled
                ? disabled
                : selected
                ? selectedInk
                : label,
            background,
          );
        }
      },
    );
    testWidgets(
      'rendered ${theme.brightness.name} bars keep text contrast and fallback',
      (t) async {
        final dark = theme.brightness == Brightness.dark;
        final surface = dark ? ShDarkTokens.surface : ShLightTokens.surface;
        final active = dark ? ShDarkTokens.label : ShLightTokens.label;
        final secondary = dark ? ShDarkTokens.label2 : ShLightTokens.label2;
        await t.pumpWidget(
          MaterialApp(
            theme: theme,
            home: DefaultTabController(
              length: 2,
              child: Scaffold(
                appBar: AppBar(
                  title: const Text('heading'),
                  bottom: const TabBar(
                    tabs: [
                      Tab(text: 'tab1'),
                      Tab(text: 'tab2'),
                    ],
                  ),
                ),
                bottomNavigationBar: NavigationBar(
                  destinations: const [
                    NavigationDestination(
                      icon: Icon(Icons.home),
                      label: 'nav1',
                    ),
                    NavigationDestination(
                      icon: Icon(Icons.edit),
                      label: 'nav2',
                    ),
                    NavigationDestination(
                      icon: Icon(Icons.lock),
                      label: 'nav3',
                      enabled: false,
                    ),
                  ],
                ),
              ),
            ),
          ),
        );
        await t.pumpAndSettle();
        _checkLabel(t, 'heading', theme.colorScheme.onSurface, surface);
        for (final name in ['tab1', 'nav1']) {
          _checkLabel(t, name, active, surface);
        }
        for (final name in ['tab2', 'nav2']) {
          _checkLabel(t, name, secondary, surface);
        }
        _checkLabel(t, 'nav3', secondary, surface);
      },
    );
    test('mobile components follow the ${theme.brightness.name} palette', () {
      final dark = theme.brightness == Brightness.dark;
      final surface = dark ? ShDarkTokens.surface : ShLightTokens.surface;
      final fill = dark ? ShDarkTokens.fill : ShLightTokens.fill;
      final separator = dark ? ShDarkTokens.separator : ShLightTokens.separator;
      final selected = dark
          ? ShDarkTokens.accentSoft
          : ShLightTokens.accentSoft;
      expect(theme.appBarTheme.backgroundColor, surface);
      expect(theme.appBarTheme.scrolledUnderElevation, 0);
      expect(theme.appBarTheme.surfaceTintColor, Colors.transparent);
      expect(theme.navigationBarTheme.height, ShSharedTokens.dockHeight);
      expect(theme.navigationBarTheme.backgroundColor, surface);
      expect(theme.navigationBarTheme.indicatorColor, selected);
      final tokens = theme.extension<ShTokens>()!;
      expect(theme.bottomSheetTheme.modalBackgroundColor, tokens.surfaceRaised);
      expect(tokens.coursePalette, hasLength(8));
      expect(theme.colorScheme.tertiaryContainer, tokens.ratingSoft);
      expect(tokens.badgeFill, const Color(0xffdb1739));
      expect(tokens.onBadge, Colors.white);
      expect(
        (tokens.onBadge.computeLuminance() + .05) /
            (tokens.badgeFill.computeLuminance() + .05),
        greaterThanOrEqualTo(4.5),
      );
      expect(theme.cardTheme.color, surface);
      expect(theme.cardTheme.margin, EdgeInsets.zero);
      expect(
        (theme.cardTheme.shape! as OutlinedBorder).side.color,
        tokens.borderSubtle,
      );
      expect(theme.chipTheme.backgroundColor, fill);
      expect(theme.chipTheme.selectedColor, tokens.chipOn);
      expect(theme.inputDecorationTheme.isDense, isTrue);
      expect(theme.inputDecorationTheme.fillColor, tokens.surfaceSunken);
      expect(
        theme.inputDecorationTheme.floatingLabelBehavior,
        FloatingLabelBehavior.never,
      );
      expect(theme.dividerTheme.color, separator);
      expect(theme.tabBarTheme.dividerColor, separator);
      expect(
        theme.textButtonTheme.style?.foregroundColor?.resolve({}),
        dark ? ShDarkTokens.accent : ShLightTokens.accent,
      );
      final filled = theme.filledButtonTheme.style!;
      expect(filled.foregroundColor!.resolve({}), theme.colorScheme.onPrimary);
      expect(filled.backgroundColor!.resolve({}), theme.colorScheme.primary);
      expect(
        filled.minimumSize!.resolve({})!.height,
        ShSharedTokens.controlMain,
      );
      final outlined = theme.outlinedButtonTheme.style!;
      expect(
        outlined.minimumSize!.resolve({})!.height,
        ShSharedTokens.controlTouch,
      );
    });
  }
}
