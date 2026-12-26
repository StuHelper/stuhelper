import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:stuhelper_native/theme/app_theme.dart';

void main() {
  for (final theme in [lightTheme, darkTheme]) {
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
      expect(theme.bottomSheetTheme.modalBackgroundColor, surface);
      expect(theme.cardTheme.color, surface);
      expect(theme.cardTheme.margin, EdgeInsets.zero);
      expect((theme.cardTheme.shape! as OutlinedBorder).side.color, separator);
      expect(theme.chipTheme.backgroundColor, fill);
      expect(theme.chipTheme.selectedColor, selected);
      expect(theme.inputDecorationTheme.isDense, isTrue);
      expect(theme.inputDecorationTheme.fillColor, fill);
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
