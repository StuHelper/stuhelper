import 'dart:io';

import 'package:flutter/services.dart';
import 'package:intl/intl.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'mobile_fixture.dart';

Future<void> loadFont(String family, String path) async {
  final bytes = File(path).readAsBytesSync();
  await (FontLoader(
    family,
  )..addFont(Future.value(ByteData.sublistView(bytes)))).load();
}

void viewport(WidgetTester t, Size size, double scale) {
  t.view.devicePixelRatio = 1;
  t.view.physicalSize = size;
  t.platformDispatcher.textScaleFactorTestValue = scale;
  addTearDown(() {
    t.view.resetDevicePixelRatio();
    t.view.resetPhysicalSize();
    t.platformDispatcher.clearTextScaleFactorTestValue();
  });
}

Future<void> journey(
  WidgetTester t,
  Locale locale,
  ThemeMode mode, {
  String? path,
}) async {
  final fixture = MobileFixture();
  await fixture.mount(t, locale: locale, mode: mode);
  Future<void> check(String name) async {
    expect(t.takeException(), isNull, reason: name);
    expect(find.byType(ShErrorCard), findsNothing, reason: name);
    if (path != null) {
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/$path/$name.png'),
      );
    }
  }

  expect(find.text('A · 302'), findsOneWidget);
  expect(
    find.text(
      DateFormat.Hm(locale.toString()).format(DateTime.utc(2026, 6, 12, 8, 10)),
    ),
    findsOneWidget,
  );
  await check('home');
  await tapKey(t, 'tab-study');
  expect(find.byType(ShSearchField), findsOneWidget);
  await check('study');
  await tapKey(t, 'tab-square');
  expect(find.text('Study group'), findsOneWidget);
  await check('square');
  await tapKey(t, 'compose');
  expect(find.byType(BottomSheet), findsOneWidget);
  await check('compose');
  fixture.router(t).pop();
  await t.pumpAndSettle();
  await tapKey(t, 'tab-me');
  expect(find.text('@synthetic'), findsOneWidget);
  await check('me');
  await t.tap(
    find.widgetWithIcon(IconButton, Icons.notifications_none_outlined),
  );
  await t.pumpAndSettle();
  expect(find.byType(ExpansionTile), findsOneWidget);
  await check('notifications');
  // The trailing filter starts off-screen at small widths, on opposite
  // edges in LTR and RTL. Verify it can be revealed and actually tapped.
  final filters = find.byType(ShPillBar);
  final last = find
      .descendant(of: filters, matching: find.byType(TextButton))
      .last;
  await t.ensureVisible(last);
  await t.pumpAndSettle();
  await t.tap(last);
  await t.pumpAndSettle();
  final selected = t.widget<ShPillBar>(filters);
  expect(selected.value, selected.items.keys.last);
  expect(
    fixture.calls
        .lastWhere((o) => o.path.endsWith('/notifications'))
        .uri
        .queryParameters['box'],
    selected.value,
  );
  fixture.router(t).pop();
  await t.pumpAndSettle();
  await t.tap(find.byIcon(Icons.settings_outlined));
  await t.pumpAndSettle();
  expect(find.byType(Choice<Locale>), findsOneWidget);
  await check('settings');
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(() async {
    await loadFont('Roboto', 'test/fonts/Latin.ttf');
    await loadFont('Noto Sans', 'test/fonts/Latin.ttf');
    // Unregistered families resolve to Ahem, which masks some CJK numerals.
    await loadFont(ShSharedTokens.font.first, 'test/fonts/CJK.otf');
    await loadFont('Noto Sans CJK SC', 'test/fonts/CJK.otf');
    await loadFont('Noto Sans Arabic', 'test/fonts/Arabic.ttf');
    await (FontLoader(
      'MaterialIcons',
    )..addFont(rootBundle.load('fonts/MaterialIcons-Regular.otf'))).load();
  });
  for (final locale in dictionaries.keys) {
    final tag = locale.toLanguageTag();
    if (const {'zh-CN', 'en-US', 'ru-RU', 'ar-EG'}.contains(tag)) {
      for (final width in [320, 375, 430]) {
        for (final mode in [ThemeMode.light, ThemeMode.dark]) {
          final path = '$tag/${mode.name}-$width';
          testWidgets(path, (t) async {
            viewport(t, Size(width.toDouble(), 812), 1);
            await journey(t, locale, mode, path: path);
          });
        }
      }
    }
    for (final size in const [Size(320, 760), Size(812, 375)]) {
      testWidgets('$tag ${size.width} system 150%', (t) async {
        viewport(t, size, 1.5);
        await journey(t, locale, ThemeMode.system);
      });
    }
  }
}
