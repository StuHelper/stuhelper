import 'dart:io';

import 'package:flutter/services.dart';
import 'package:intl/intl.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'package:stuhelper_native/features/auth/login.dart';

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
  final fixture = MobileFixture(gallery: true)..capabilities.add('wiki');
  await fixture.mount(t, locale: locale, mode: mode);
  Future<void> check(String name) async {
    expect(t.takeException(), isNull, reason: name);
    expect(find.byType(ShErrorCard), findsNothing, reason: name);
    if (path != null) {
      if ((name == 'study' || name == 'teachers') &&
          locale.languageCode == 'ar' &&
          t.getSize(find.byType(MaterialApp)).width >= 375) {
        final tabs = find.byType(ShTabBar);
        expect(t.widget<ShTabBar>(tabs).items, hasLength(4));
        final scroll = find.descendant(
          of: tabs,
          matching: find.byType(Scrollable),
        );
        expect(t.state<ScrollableState>(scroll).position.maxScrollExtent, 0);
      }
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
  await t.tap(find.byType(ShMenuButton));
  await t.pumpAndSettle();
  expect(find.byType(ShSidebarDrawer), findsOneWidget);
  expect(find.byKey(const ValueKey('compose')).hitTestable(), findsNothing);
  await check('sidebar');
  Scaffold.of(t.element(find.byType(ShSidebarDrawer))).closeDrawer();
  await t.pumpAndSettle();
  Future<void> selectTab(String key) async {
    final tab = find.descendant(
      of: find.byType(ShTabBar),
      matching: find.text(dictionaries[locale]![key]!),
    );
    await t.ensureVisible(tab);
    await t.pumpAndSettle();
    await t.tap(tab);
    await t.pumpAndSettle();
  }

  await selectTab('nav.discover');
  expect(find.byType(ShMasonryGrid), findsOneWidget);
  await check('discover');
  await selectTab('mobile.campus');
  await tapKey(t, 'tab-study');
  expect(find.byType(ShSearchField), findsOneWidget);
  await check('study');
  await selectTab('nav.teachers');
  expect(find.text('A. Lin'), findsOneWidget);
  await check('teachers');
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
  await t.tap(find.byType(ShBell));
  await t.pumpAndSettle();
  expect(shIcon(ShIconName.settings), findsOneWidget);
  expect(find.byType(ExpansionTile), findsNothing);
  expect(find.byKey(const ValueKey('tab-me')), findsNothing);
  await check('notifications');
  // The trailing filter starts off-screen at small widths, on opposite
  // edges in LTR and RTL. Verify it can be revealed and actually tapped.
  await t.tap(shIcon(ShIconName.slidersHorizontal));
  await t.pumpAndSettle();
  final filters = find.byType(ShTabBar);
  final last = find
      .descendant(of: filters, matching: find.byType(TextButton))
      .last;
  await t.ensureVisible(last);
  await t.pumpAndSettle();
  await t.tap(last);
  await t.pumpAndSettle();
  final selected = t.widget<ShTabBar>(filters);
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
  await t.tap(shIcon(ShIconName.settings));
  await t.pumpAndSettle();
  expect(find.byType(ShSelectRow<Locale>), findsOneWidget);
  expect(find.byKey(const ValueKey('tab-me')), findsNothing);
  // Capture the initial viewport before scrolling to the sign-out action.
  expect(
    find.text(dictionaries[locale]!['security.title']!).hitTestable(),
    findsOneWidget,
  );
  expect(find.text('\u2066@synthetic\u2069'), findsOneWidget);
  await check('settings');
  final logout = find.text(dictionaries[locale]!['auth.logout']!);
  await t.ensureVisible(logout);
  await t.pumpAndSettle();
  expect(logout.hitTestable(), findsOneWidget);
  expect(
    DefaultTextStyle.of(t.element(logout)).style.fontFamilyFallback,
    ShSharedTokens.font,
  );
  await t.pumpWidget(const SizedBox.shrink());
  final gated = MobileFixture(gated: true);
  await gated.mount(t, locale: locale, mode: mode);
  expect(find.byType(ShEligibilityBanner), findsOneWidget);
  expect(find.byType(ShQuickRail), findsOneWidget);
  await check('home_unverified');
  await t.pumpWidget(const SizedBox.shrink());
  final guest = MobileFixture(
    guest: true,
    consent: true,
    multipleDocuments: true,
  )..capabilities.add('auth.oidc');
  await guest.mount(t, locale: locale, mode: mode);
  expect(find.byKey(const ValueKey('sign-in')), findsOneWidget);
  await check('home_guest');
  guest.router(t).go('/auth');
  await t.pumpAndSettle();
  expect(find.byType(LanguagePill), findsOneWidget);
  expect(find.byKey(const ValueKey('tab-me')), findsNothing);
  await check('login');
  final login = guest.session.local('student', 'example');
  await t.pumpAndSettle();
  await login;
  await t.pumpAndSettle();
  expect(guest.router(t).state.uri.path, '/consent');
  expect(find.byType(CheckboxListTile), findsOneWidget);
  expect(ShSharedTokens.bandHeight, 0);
  expect(find.byType(ShSectionGroup), findsOneWidget);
  final consent = t.getRect(find.byType(ShSectionGroup));
  expect(consent.left, 12);
  expect(consent.right, t.getSize(find.byType(MaterialApp)).width - 12);
  await check('consent');
}

Future<void> loadGoldenFonts() async {
  await loadFont('Roboto', 'test/fonts/Latin.ttf');
  await loadFont('Noto Sans', 'test/fonts/Latin.ttf');
  // Unregistered families resolve to Ahem, which masks some CJK numerals.
  await loadFont(ShSharedTokens.font.first, 'test/fonts/CJK.otf');
  await loadFont('Noto Sans CJK SC', 'test/fonts/CJK.otf');
  await loadFont('Noto Sans Arabic', 'test/fonts/Arabic.ttf');
  await (FontLoader(
    'MaterialIcons',
  )..addFont(rootBundle.load('fonts/MaterialIcons-Regular.otf'))).load();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadGoldenFonts);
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
  }
}
