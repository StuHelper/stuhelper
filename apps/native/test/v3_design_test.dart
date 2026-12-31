import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart' show DioException, RequestOptions, ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart' show AppRouteMeta;
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/catalog/catalog.dart'
    show TeacherCard;
import 'package:stuhelper_native/features/catalog/discovery.dart'
    show DirectoryHeader;
import 'package:stuhelper_native/features/community/posts.dart'
    show ShXhsNoteCard;

import 'mobile_fixture.dart';
import 'transport.dart' show response;

String _label(String key) => dictionaries[const Locale('en', 'US')]![key]!;

enum _Failure { denied, server, offline }

class _SquareFixture extends MobileFixture {
  _Failure? failure = _Failure.denied;
  bool denyMine = false;

  @override
  ResponseBody handle(RequestOptions request) {
    final path = request.uri.path;
    final mine = path.endsWith('/me/groups');
    if (mine && denyMine) {
      calls.add(request);
      return response({'code': 'forbidden'}, status: 403);
    }
    if (failure != null &&
        (path.endsWith('/community/meta') || path.endsWith('/east/groups'))) {
      calls.add(request);
      if (failure == _Failure.offline) {
        throw DioException.connectionError(
          requestOptions: request,
          reason: 'offline',
        );
      }
      if (failure == _Failure.server) {
        return response({'code': 'internal'}, status: 500);
      }
      return response({'code': 'eligibility_required'}, status: 403)
        ..headers['x-eligibility-missing'] = ['campus'];
    }
    if (mine || path.endsWith('/east/groups')) {
      calls.add(request);
      return response({
        'items': [
          {
            'id': 'club',
            'name': mine ? 'My club' : 'Campus club',
            'short_code': '1234567890',
            'school': 'east',
            'kind': 'study',
            'description': 'Class',
            'visibility': 'school',
            'join_mode': 'approval',
            'tags': ['Math'],
            'member_limit': 100,
            'member_count': 3,
            'revision': 1,
            'state': 'published',
            'created_at': sampleTime,
            'updated_at': sampleTime,
          },
        ],
      });
    }
    return super.handle(request);
  }
}

class _StudyFixture extends MobileFixture {
  _StudyFixture() : super(gallery: true);

  bool deny = false;

  @override
  ResponseBody handle(RequestOptions request) {
    if (request.uri.path.endsWith('/teachers') &&
        request.uri.queryParameters['q'] == 'empty') {
      calls.add(request);
      return response({
        'facets': {'campuses': <Object>[], 'departments': <Object>[]},
        'items': <Object>[],
        'total': 0,
        'next_cursor': '',
      });
    }
    if (deny &&
        const {
          'courses',
          'resources',
          'teachers',
          'reviews',
        }.contains(request.uri.pathSegments.last)) {
      calls.add(request);
      return response({'code': 'eligibility_required'}, status: 403)
        ..headers['x-eligibility-missing'] = ['campus'];
    }
    return super.handle(request);
  }
}

Future<void> _selectStudyTab(WidgetTester t, String name) async {
  final tabs = find.byType(ShTabBar);
  final bar = t.widget<ShTabBar>(tabs);
  if (bar.value == name) return;
  final tab = find.descendant(of: tabs, matching: find.text(bar.items[name]!));
  await t.ensureVisible(tab);
  await t.pumpAndSettle();
  await t.tap(tab);
  await t.pumpAndSettle();
}

class _CourseFailure extends MobileFixture {
  @override
  ResponseBody handle(RequestOptions request) {
    if (request.uri.path.endsWith('/courses')) {
      calls.add(request);
      return response({'code': 'internal'}, status: 500);
    }
    return super.handle(request);
  }
}

class _ImageFixture extends MobileFixture {
  @override
  ResponseBody handle(RequestOptions request) {
    if (!request.path.contains('/images/')) return super.handle(request);
    calls.add(request);
    return ResponseBody.fromBytes(
      base64Decode(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
      ),
      200,
      headers: {
        'content-type': ['image/png'],
        'cache-control': ['no-store'],
      },
    );
  }
}

void main() {
  testWidgets('Study keeps the same header and 403 card on all four tabs', (
    t,
  ) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(375, 812);
    addTearDown(t.view.resetDevicePixelRatio);
    addTearDown(t.view.resetPhysicalSize);
    final f = _StudyFixture();
    await f.mount(t, locale: const Locale('zh', 'CN'), mode: ThemeMode.dark);
    f.deny = true;
    await tapKey(t, 'tab-study');
    final header = find.byType(DirectoryHeader);
    final error = find.byType(ShErrorCard);
    final card = find.descendant(of: error, matching: find.byType(ShCard));
    final baseline = t.getRect(header);
    final bounds = t.getRect(card);
    expect(bounds.left, 12);
    expect(bounds.right, 375 - 12);
    expect(bounds.top - baseline.bottom, 14);
    for (final name in ['courses', 'resources', 'teachers', 'reviews']) {
      await _selectStudyTab(t, name);
      expect(t.widget<ShTabBar>(find.byType(ShTabBar)).value, name);
      expect(t.getRect(header), baseline, reason: name);
      expect(
        find.ancestor(of: header, matching: find.byType(PinnedHeaderSliver)),
        findsOneWidget,
      );
      for (final type in [
        ShNav,
        ShTabBar,
        ShSearchField,
        ShFilterChipBar,
        ShHairline,
      ]) {
        expect(
          find.descendant(of: header, matching: find.byType(type)),
          findsOneWidget,
          reason: name,
        );
      }
      final failure = t.widget<ShErrorCard>(error).error;
      expect(statusOf(failure), 403);
      expect(problemKey(failure), 'error.eligibility_required');
      final rect = t.getRect(card);
      expect(rect.left, closeTo(bounds.left, .5), reason: name);
      expect(rect.right, closeTo(bounds.right, .5), reason: name);
      expect(rect.top, closeTo(bounds.top, .5), reason: name);
    }
  });

  testWidgets(
    'Teacher grids inset only data rows and respect standalone page padding',
    (t) async {
      final f = _StudyFixture();
      await f.mount(t);
      await tapKey(t, 'tab-study');
      await _selectStudyTab(t, 'teachers');
      final width = t.getSize(find.byType(MaterialApp)).width;
      final header = find.byType(DirectoryHeader);
      void checkRows(double inset) {
        final cards = find.byType(TeacherCard);
        expect(cards, findsNWidgets(6));
        for (var i = 0; i < 6; i += 2) {
          final left = t.getRect(cards.at(i));
          final right = t.getRect(cards.at(i + 1));
          expect(left.left, inset);
          expect(right.right, width - inset);
          expect(right.left - left.right, 7);
          expect(
            left.top,
            i == 0
                ? t.getRect(header).bottom + 7
                : t.getRect(cards.at(i - 2)).bottom,
          );
        }
      }

      checkRows(10);
      await t.enterText(find.byType(TextField), 'empty');
      await t.testTextInput.receiveAction(TextInputAction.search);
      await t.pumpAndSettle();
      final empty = t.getRect(find.byType(ShEmptyState));
      expect(empty.left, 0);
      expect(empty.right, width);
      expect(empty.top, t.getRect(header).bottom);
      f.deny = true;
      f.router(t).go('/teachers');
      await t.pumpAndSettle();
      final error = find.byType(ShErrorCard);
      final card = find.descendant(of: error, matching: find.byType(ShCard));
      expect(t.getRect(card).left, ShSharedTokens.spacePage);
      expect(t.getRect(card).right, width - ShSharedTokens.spacePage);
      f.deny = false;
      await t.tap(find.text(_label('common.retry')));
      await t.pumpAndSettle();
      checkRows(ShSharedTokens.spacePage);
    },
  );

  test('Both themes reserve semibold for focal displays', () {
    for (final theme in [lightTheme, darkTheme]) {
      final text = theme.textTheme;
      expect(text.titleMedium?.fontWeight, FontWeight.w500);
      expect(text.headlineMedium?.fontWeight, FontWeight.w600);
      expect(text.titleLarge?.fontWeight, FontWeight.w600);
      expect(text.displaySmall?.fontWeight, FontWeight.w600);
      expect(text.bodyMedium?.fontWeight, FontWeight.w400);
      expect(text.bodySmall?.fontWeight, FontWeight.w400);
      expect(text.labelSmall?.fontWeight, FontWeight.w400);
      expect(theme.appBarTheme.titleTextStyle?.fontWeight, FontWeight.w500);
      expect(theme.tabBarTheme.labelStyle?.fontWeight, FontWeight.w500);
      expect(
        theme.tabBarTheme.unselectedLabelStyle?.fontWeight,
        FontWeight.w400,
      );
      for (final button in [
        theme.filledButtonTheme.style,
        theme.textButtonTheme.style,
        theme.elevatedButtonTheme.style,
        theme.outlinedButtonTheme.style,
      ]) {
        final label = button?.textStyle?.resolve({});
        expect(label?.fontWeight, FontWeight.w500);
        expect(label?.fontFamily, text.labelLarge?.fontFamily);
        expect(label?.fontFamilyFallback, ShSharedTokens.font);
      }
    }
  });

  testWidgets(
    'Home, Study and denied Square render medium emphasis and regular secondary labels',
    (t) async {
      final f = _SquareFixture();
      await f.mount(t, locale: const Locale('zh', 'CN'));
      FontWeight? weight(Finder parent, [String? label]) {
        final rich = find.descendant(
          of: parent,
          matching: label == null
              ? find.byType(RichText)
              : find.text(label, findRichText: true),
        );
        return t.widget<RichText>(rich).text.style?.fontWeight;
      }

      void checkSelection(String root) {
        for (final name in ['campus', 'study', 'square', 'me']) {
          expect(
            weight(find.byKey(ValueKey('tab-$name'))),
            name == root ? FontWeight.w500 : FontWeight.w400,
          );
        }
        final tabs = find.byType(ShTabBar);
        final bar = t.widget<ShTabBar>(tabs);
        for (final item in bar.items.entries) {
          expect(
            weight(tabs, item.value),
            item.key == bar.value ? FontWeight.w500 : FontWeight.w400,
          );
        }
      }

      checkSelection('campus');
      expect(weight(find.byType(ShSchoolPill)), FontWeight.w500);
      await tapKey(t, 'tab-study');
      checkSelection('study');
      final filters = find.byType(ShFilterChipBar);
      final chips = t.widget<ShFilterChipBar>(filters);
      for (final item in chips.items.entries) {
        expect(
          weight(filters, item.value),
          item.key == chips.value ? FontWeight.w500 : FontWeight.w400,
        );
      }
      await tapKey(t, 'tab-square');
      checkSelection('square');
      final card = find.byType(ShErrorCard);
      final title = t.element(card).tr('error.eligibility_required');
      expect(weight(card, title), FontWeight.w500);
      expect(t.widget<Text>(find.text(title)).style?.fontSize, 15.5);
    },
  );

  testWidgets(
    'Square keeps one centered pinned header through denials and recovers its filters',
    (t) async {
      const locale = Locale('zh', 'CN');
      final labels = dictionaries[locale]!;
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(375, 812);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      final f = _SquareFixture();
      await f.mount(t, locale: locale, mode: ThemeMode.dark);
      await tapKey(t, 'tab-square');
      final header = find.byType(ShSquareHeader);
      final tabs = find.byType(ShTabBar);
      final error = find.byType(ShErrorCard);
      final card = find.descendant(of: error, matching: find.byType(ShCard));
      final width = t.getSize(find.byType(MaterialApp)).width;
      Rect checkDenied() {
        expect(header, findsOneWidget);
        expect(
          find.ancestor(of: header, matching: find.byType(PinnedHeaderSliver)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: header, matching: find.byType(ShMenuButton)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: header, matching: shIcon(ShIconName.search)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: header, matching: find.byType(ShHairline)),
          findsOneWidget,
        );
        expect(t.getCenter(tabs).dx, closeTo(width / 2, .1));
        expect(t.getTopLeft(tabs).dx, greaterThan(0));
        expect(shIcon(ShIconName.slidersHorizontal), findsNothing);
        expect(find.byType(ShFilterChipBar), findsNothing);
        expect(
          find.descendant(of: card, matching: shIcon(ShIconName.shieldCheck)),
          findsOneWidget,
        );
        final bounds = t.getRect(card);
        expect(bounds.left, 12);
        expect(bounds.right, width - 12);
        expect(bounds.top - t.getRect(header).bottom, 14);
        final title = t.widget<Text>(
          find.text(labels['error.eligibility_required']!),
        );
        expect(title.textAlign, TextAlign.center);
        expect(title.style?.fontWeight, FontWeight.w500);
        expect(title.style?.color, ShTokens.dark.label);
        return t.getRect(header);
      }

      final posts = checkDenied();
      final postsCard = t.getRect(card);
      expect(t.widget<ShTabBar>(tabs).value, 'community');
      await t.tap(find.text(labels['groups.title']!));
      await t.pump();
      expect(t.getRect(header), posts);
      await t.pumpAndSettle();
      expect(t.widget<ShTabBar>(tabs).value, 'groups');
      expect(checkDenied(), posts);
      expect(t.getRect(card), postsCard);
      expect(
        f.calls.where((r) => r.uri.path.endsWith('/east/groups')),
        hasLength(1),
      );
      await t.tap(find.text(labels['common.retry']!));
      await t.pump();
      expect(t.getRect(header), posts);
      await t.pumpAndSettle();
      expect(checkDenied(), posts);
      f.failure = null;
      await t.tap(find.text(labels['common.retry']!));
      await t.pumpAndSettle();
      expect(error, findsNothing);
      expect(shIcon(ShIconName.slidersHorizontal), findsOneWidget);
      expect(find.byType(ShFilterChipBar), findsOneWidget);
      expect(
        find.descendant(of: header, matching: find.byType(ShHairline)),
        findsOneWidget,
      );
      final chips = find.descendant(
        of: find.byType(ShFilterChipBar),
        matching: find.byType(TextButton),
      );
      final scroll = find.descendant(
        of: find.byType(ShFilterChipBar),
        matching: find.byType(Scrollable),
      );
      expect(t.getRect(scroll).left, 12);
      expect(t.getRect(scroll).right, width - 12);
      final position = t.state<ScrollableState>(scroll).position;
      position.jumpTo(position.maxScrollExtent);
      await t.pumpAndSettle();
      expect(t.getRect(chips.last).right, lessThanOrEqualTo(width - 12));
      await t.tap(chips.last);
      await t.pumpAndSettle();
      expect(
        f.calls
            .lastWhere((o) => o.path.endsWith('/groups'))
            .uri
            .queryParameters['kind'],
        t.widget<ShFilterChipBar>(find.byType(ShFilterChipBar)).items.keys.last,
      );
    },
  );

  testWidgets(
    'Square keeps one row on server and network errors and retires filters on pause',
    (t) async {
      final f = _SquareFixture()..failure = _Failure.server;
      await f.mount(t);
      await tapKey(t, 'tab-square');
      final header = find.byType(ShSquareHeader);
      final posts = t.getRect(header);
      final retry = find.text(_label('common.retry'));
      void singleRow() {
        expect(t.getRect(header), posts);
        expect(t.widget<ShSquareHeader>(header).channels, isNull);
        expect(t.widget<ShSquareHeader>(header).filter, isNull);
      }

      singleRow();
      await t.tap(find.text(_label('groups.title')));
      await t.pumpAndSettle();
      final card = find.byType(ShErrorCard);
      expect(statusOf(t.widget<ShErrorCard>(card).error), 500);
      singleRow();
      f.failure = _Failure.offline;
      await t.tap(retry);
      await t.pumpAndSettle();
      expect(problemKey(t.widget<ShErrorCard>(card).error), 'error.network');
      singleRow();
      f.failure = null;
      await t.tap(retry);
      await t.pumpAndSettle();
      expect(find.text('Campus club'), findsOneWidget);
      expect(t.getRect(header).height, greaterThan(posts.height));
      final s = f.session;
      final epoch = s.denialEpoch;
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pump();
      expect(s.denialEpoch, greaterThan(epoch));
      expect(find.text('Campus club'), findsNothing);
      singleRow();
      s.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      // The visible group list is restored by the verified foreground read.
      expect(find.text('Campus club'), findsOneWidget);
      expect(retry, findsNothing);
      expect(find.byType(ShFilterChipBar), findsOneWidget);
      await t.tap(find.text(_label('groups.tabs.mine')));
      await t.pumpAndSettle();
      expect(
        t.widget<ShFilterChipBar>(find.byType(ShFilterChipBar)).value,
        'mine',
      );
      expect(find.text('My club'), findsOneWidget);
      expect(f.calls.where((r) => r.path.endsWith('/me/groups')), hasLength(1));
      s.http.invalidateAuthorization();
      await t.pumpAndSettle();
      singleRow();
      expect(find.text('My club'), findsNothing);
      final fallback = find.ancestor(
        of: find.text(_label('error.forbidden')),
        matching: find.byType(ShCard),
      );
      expect(t.getRect(fallback).left, 12);
      await t.tap(retry);
      await t.pumpAndSettle();
      expect(find.text('My club'), findsOneWidget);
      expect(
        t.widget<ShFilterChipBar>(find.byType(ShFilterChipBar)).value,
        'mine',
      );
    },
  );

  testWidgets(
    'Pages never notifies its parent on mount or after a stale failure',
    (t) async {
      final f = MobileFixture();
      final request = Completer<Slice<String>>();
      final events = <Object?>[];
      final ext = StuHelperNativeExtension(
        id: 'test',
        routes: {
          'paged': AppRouteMeta(
            titleKey: 'common.choose',
            sliver: true,
            school: true,
            view: (_) => StatefulBuilder(
              builder: (_, set) => Pages<String>(
                (_) => request.future,
                (item, _) => Text(item),
                onError: (error) => set(() => events.add(error)),
              ),
            ),
          ),
        },
      );
      await f.mount(t, extensions: [ext]);
      f.router(t).go('/paged');
      await t.pumpAndSettle();
      expect(find.byType(Pages<String>), findsOneWidget);
      expect(events, isEmpty);
      f.session.http.invalidateAuthorization();
      request.completeError(StateError('Access changed'));
      await t.pumpAndSettle();
      expect(events, isEmpty);
      expect(find.text(_label('common.retry')), findsOneWidget);
      expect(find.byType(ShErrorCard), findsNothing);
    },
  );

  testWidgets('Home course errors align with the quick rail at 10 pixels', (
    t,
  ) async {
    final f = _CourseFailure();
    await f.mount(t);
    final error = find.byType(ShErrorCard);
    expect(statusOf(t.widget<ShErrorCard>(error).error), 500);
    final card = t.getRect(
      find.descendant(of: error, matching: find.byType(ShCard)),
    );
    final rail = t.getRect(find.byType(ShQuickRail));
    expect(card.left, 10);
    expect(card.left, rail.left);
    expect(card.right, rail.right);
  });

  testWidgets(
    'padded routes only add a second inset when explicitly requested',
    (t) async {
      final f = MobileFixture();
      final ext = StuHelperNativeExtension(
        id: 'test',
        routes: {
          'padded': AppRouteMeta(
            titleKey: 'common.choose',
            view: (_) => ScopedRouteContent<void>(
              'padded',
              Column(
                children: [
                  ShErrorCard(const FormatException(), () {}),
                  ShErrorCard(const FormatException(), () {}, inset: true),
                ],
              ),
              sliver: false,
            ),
          ),
        },
      );
      await f.mount(t, extensions: [ext]);
      f.router(t).go('/padded');
      await t.pumpAndSettle();
      final cards = find.byType(ShCard);
      final pageInset = t.getRect(cards.first).left;
      expect(pageInset, ShSharedTokens.spacePage);
      expect(t.getRect(cards.last).left, pageInset + 12);
      f.session.http.invalidateAuthorization();
      await t.pumpAndSettle();
      expect(cards, findsNothing);
      expect(t.getRect(find.text(_label('error.forbidden'))).left, pageInset);
    },
  );

  testWidgets(
    '320px RTL Groups aligns slots, isolated counts and both error states',
    (t) async {
      const locale = Locale('ar', 'EG');
      final labels = dictionaries[locale]!;
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 820);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      final f = _SquareFixture()..failure = _Failure.server;
      final ext = StuHelperNativeExtension(
        id: 'test',
        routes: {
          for (final name in ['clubs', 'joined'])
            name: AppRouteMeta(
              titleKey: 'common.choose',
              view: (_) => const SizedBox.shrink(),
            ),
        },
        entries: [
          for (final (i, name) in ['clubs', 'joined'].indexed)
            NativeSlotEntry(
              slot: MobileSlot.groupsDirectory,
              route: name,
              icon: MobileIcon.sparkles,
              order: i,
            ),
        ],
      );
      await f.mount(t, locale: locale, extensions: [ext]);
      f.router(t).go('/groups');
      await t.pumpAndSettle();
      final section = find.byType(ShSectionGroup);
      expect(Directionality.of(t.element(section)), TextDirection.rtl);
      expect(
        find.descendant(of: section, matching: find.byType(ShCompactRow)),
        findsNWidgets(2),
      );
      expect(
        find.descendant(of: section, matching: find.byType(ShHairline)),
        findsOneWidget,
      );
      final slots = t.getRect(
        find.descendant(of: section, matching: find.byType(ShCard)),
      );
      expect(slots.left, 10);
      expect(slots.right, 310);
      void checkInset(Finder card) {
        expect(t.getRect(card).left, 12);
        expect(t.getRect(card).right, 308);
      }

      checkInset(
        find.descendant(
          of: find.byType(ShErrorCard),
          matching: find.byType(ShCard),
        ),
      );
      f.failure = null;
      await t.tap(find.text(labels['common.retry']!));
      await t.pumpAndSettle();
      expect(
        find.widgetWithText(ShMicroTag, '\u20663 / 100\u2069'),
        findsOneWidget,
      );
      f.denyMine = true;
      await t.tap(find.text(labels['groups.tabs.mine']!));
      await t.pumpAndSettle();
      expect(f.calls.where((r) => r.path.endsWith('/me/groups')), hasLength(1));
      expect(find.byType(Pages<Group>), findsNothing);
      checkInset(
        find.ancestor(
          of: find.text(labels['error.forbidden']!),
          matching: find.byType(ShCard),
        ),
      );
      f.denyMine = false;
      await t.tap(find.text(labels['common.retry']!));
      await t.pumpAndSettle();
      expect(find.text('My club'), findsOneWidget);
    },
  );

  testWidgets(
    'root guest prompts sit below one divider with space before login',
    (t) async {
      final f = MobileFixture(guest: true);
      await f.mount(t);
      expect(
        find.descendant(
          of: find.byType(ShNav),
          matching: find.byType(ShHairline),
        ),
        findsOneWidget,
      );
      await tapKey(t, 'tab-study');
      for (final type in [DirectoryHeader, ShSquareHeader]) {
        if (type == ShSquareHeader) await tapKey(t, 'tab-square');
        final header = find.byType(type);
        expect(
          find.descendant(of: header, matching: find.byType(ShHairline)),
          findsOneWidget,
        );
        expect(t.widget<ShNav>(find.byType(ShNav)).hairline, isFalse);
        final login = find.byKey(const ValueKey('sign-in'));
        final bounds = t.getRect(
          find.ancestor(of: login, matching: find.byType(ShCard)),
        );
        expect(bounds.left, 12);
        expect(bounds.top - t.getRect(header).bottom, 14);
        expect(
          t.getTopLeft(login).dy -
              t.getBottomLeft(find.text(_label('account.signInHint'))).dy,
          12,
        );
      }
    },
  );

  test('V3 preserves the avatar hash and uses elevated, compact surfaces', () {
    expect(ShTokens.light.bg, const Color(0xfff5f5f7));
    expect(ShTokens.dark.bg, const Color(0xff111113));
    expect(ShTokens.light.shadowCard.last.blurRadius, 3);
    expect(ShTokens.dark.shadowCard, hasLength(1));
    expect(ShSharedTokens.dockHeight, 44);
    for (final t in [ShTokens.light, ShTokens.dark]) {
      expect(t.bg, isNot(t.surface));
      expect(t.chipOn, t.accentFill);
      expect(t.shadowCard.first.spreadRadius, .5);
      expect(t.shadowCard.first.color, t.borderSubtle);
      expect(t.coursePalette.map((v) => v.fg).toSet(), hasLength(8));
      expect(t.avatarFor(''), (fg: t.avatar1, bg: t.avatar1Bg));
      expect(t.avatarFor('🌱'), (fg: t.avatar6, bg: t.avatar6Bg));
      expect('abcdef'.split('').map(t.avatarFor).toSet(), hasLength(6));
    }
  });
  testWidgets(
    'rasterizes the complete manifest including the filled variants',
    (t) async {
      await t.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Wrap(
              children: [
                for (final glyph in ShIconName.values)
                  for (final filled in [false, true])
                    ShIcon(glyph, filled: filled),
              ],
            ),
          ),
        ),
      );
      expect(ShIconName.values, hasLength(67));
      expect(find.byType(ShIcon), findsNWidgets(134));
    },
  );

  testWidgets(
    'narrow RTL home keeps the tools on one line with system text scaling',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 760);
      t.platformDispatcher.textScaleFactorTestValue = 1.5;
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
      final f = MobileFixture();
      await f.mount(t, locale: const Locale('ar', 'EG'), mode: ThemeMode.dark);
      final labels = t.widgetList<Text>(
        find.descendant(
          of: find.byType(ShQuickRail),
          matching: find.byType(Text),
        ),
      );
      expect(labels, hasLength(5));
      expect(
        labels.every(
          (w) => w.maxLines == 1 && w.overflow == TextOverflow.ellipsis,
        ),
        isTrue,
      );
    },
  );

  testWidgets(
    'short labels are rail-only and additional tools keep route parameters',
    (t) async {
      final f = MobileFixture();
      final ext = StuHelperNativeExtension(
        id: 'test',
        routes: {
          for (var i = 0; i < 5; i++)
            'tool$i': AppRouteMeta(
              titleKey: 'common.choose',
              view: (c) => Text(c.param('mode')),
            ),
        },
        entries: [
          for (var i = 0; i < 5; i++)
            NativeSlotEntry(
              slot: MobileSlot.homeServices,
              route: 'tool$i',
              icon: MobileIcon.sparkles,
              order: i,
              shortLabelKey: 'common.all',
              params: {'mode': 'tool$i'},
            ),
        ],
      );
      await f.mount(t, extensions: [ext]);
      expect(shIcon(ShIconName.sparkles), findsNWidgets(4));
      expect(
        find.descendant(
          of: find.byType(ShQuickRail),
          matching: find.text(
            dictionaries[const Locale('en', 'US')]!['common.all']!,
          ),
        ),
        findsNWidgets(4),
      );
      await t.tap(shIcon(ShIconName.layoutGrid));
      await t.pumpAndSettle();
      final entries = find.descendant(
        of: find.byType(BottomSheet),
        matching: shIcon(ShIconName.sparkles),
      );
      expect(entries, findsNWidgets(5));
      await t.tap(entries.last);
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.toString(), '/tool4?mode=tool4');
    },
  );

  testWidgets('home and square reload photo covers after a tab switch', (
    t,
  ) async {
    final f = _ImageFixture()..postImages = 1;
    await f.mount(t);
    final cover = find.descendant(
      of: find.byType(ShXhsNoteCard),
      matching: find.byType(ShScopedImage),
    );
    for (final tab in ['tab-campus', 'tab-square']) {
      if (tab == 'tab-square') await tapKey(t, tab);
      final first = t.widget<ShScopedImage>(cover);
      await tapKey(t, 'tab-me');
      expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
      final before = f.calls.length;
      await tapKey(t, tab);
      expect(cover, findsOneWidget);
      expect(t.widget<ShScopedImage>(cover).bytes, isNot(same(first.bytes)));
      expect(
        f.calls.skip(before).where((o) => o.path.contains('/images/')),
        hasLength(1),
      );
    }
  });

  testWidgets('a photo cover keeps its read scope and disappears on pause', (
    t,
  ) async {
    final f = _ImageFixture()..postImages = 3;
    await f.mount(t);
    await tapKey(t, 'tab-square');
    final images = find.descendant(
      of: find.byType(ShXhsNoteCard),
      matching: find.byType(ShScopedImage),
    );
    expect(images, findsOneWidget);
    expect(
      find.ancestor(of: images, matching: find.byType(ProtectedContentScope)),
      findsWidgets,
    );
    final image = t.widget<ShScopedImage>(images);
    expect(image.fit, BoxFit.cover);
    expect(image.scope?.effectiveSchool, 'east');
    expect(image.purpose, DeliveryPurpose.memoryOnly);
    f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
    await t.pumpAndSettle();
    expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
  });

  testWidgets(
    'the sidebar projects authorized metadata, preserves parameters and leaves the page stationary',
    (t) async {
      final f = MobileFixture();
      final ext = StuHelperNativeExtension(
        id: 'test',
        routes: {
          'sampleTool': AppRouteMeta(
            titleKey: 'common.choose',
            view: (c) => Text(c.param('mode')),
          ),
          'otherTool': AppRouteMeta(
            titleKey: 'common.choose',
            permission: 'hidden',
            view: (_) => const SizedBox.shrink(),
          ),
        },
        entries: [
          for (final slot in [
            MobileSlot.profileIdentity,
            MobileSlot.meSummary,
            MobileSlot.homeServices,
          ])
            NativeSlotEntry(
              slot: slot,
              route: 'sampleTool',
              order: 1,
              icon: MobileIcon.sparkles,
              params: {'mode': 'sample'},
            ),
          const NativeSlotEntry(
            slot: MobileSlot.profileServices,
            route: 'otherTool',
            order: 2,
            icon: MobileIcon.shield,
          ),
        ],
      );
      await f.mount(t, extensions: [ext]);
      final original = t.getTopLeft(find.byType(ShQuickRail));
      final calls = f.calls.length;
      await t.tap(find.byType(ShMenuButton));
      await t.pumpAndSettle();
      expect(t.getTopLeft(find.byType(ShQuickRail)), original);
      final drawer = find.byType(ShSidebarDrawer);
      final item = find.descendant(
        of: drawer,
        matching: shIcon(ShIconName.sparkles),
      );
      expect(item, findsOneWidget);
      expect(
        find.descendant(of: drawer, matching: shIcon(ShIconName.shield)),
        findsNothing,
      );
      expect(f.calls, hasLength(calls));
      await t.tap(item);
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.toString(), '/sampleTool?mode=sample');
      expect(find.byKey(const ValueKey('compose')), findsNothing);
      f.router(t).pop();
      await t.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('compose')).hitTestable(),
        findsOneWidget,
      );
      final before = f.calls.length;
      await tapKey(t, 'tab-me');
      expect(shIcon(ShIconName.sparkles), findsOneWidget);
      expect(f.calls.skip(before).map((o) => o.uri.path), [
        endsWith('/favorites/items'),
      ]);
      await t.tap(find.byType(ShMenuButton));
      await t.pumpAndSettle();
      expect(drawer, findsOneWidget);
      await t.tap(
        find.descendant(of: drawer, matching: shIcon(ShIconName.settings)),
      );
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.path, '/settings');
    },
  );

  testWidgets(
    'campus discovery is opt-in and the channel is part of the paged request',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      expect(f.calls.where((r) => r.path.endsWith('/community/meta')), isEmpty);
      expect(find.byType(ShXhsNoteCard), findsNWidgets(2));
      await t.tap(find.text(_label('nav.discover')));
      await t.pumpAndSettle();
      expect(find.byType(ShQuickRail), findsNothing);
      expect(find.byType(ShXhsNoteCard), findsNWidgets(3));
      await t.tap(find.text(_label('community.course')).first);
      await t.pumpAndSettle();
      expect(
        f.calls
            .lastWhere((r) => r.path.endsWith('/community/posts'))
            .uri
            .queryParameters['channel'],
        'course',
      );
      await t.tap(find.text(_label('mobile.campus')));
      await t.pumpAndSettle();
      expect(find.byType(ShQuickRail), findsOneWidget);
      expect(
        f.calls.where((r) => r.path.endsWith('/next-class-day')),
        hasLength(1),
      );
    },
  );

  testWidgets('notification category tiles retain independent read scopes', (
    t,
  ) async {
    final f = MobileFixture();
    await f.mount(t);
    f.router(t).go('/notifications');
    await t.pumpAndSettle();
    String? current() => f.calls
        .lastWhere((o) => o.path.endsWith('/notifications'))
        .uri
        .queryParameters['box'];
    for (final name in ['interaction', 'system']) {
      await t.tap(find.text(_label('mobile.$name')).first);
      await t.pumpAndSettle();
      expect(current(), name);
      await t.tap(find.text(_label('mobile.$name')).first);
      await t.pumpAndSettle();
      expect(current(), isNull);
    }
    for (final box in ['review', 'verification']) {
      await t.tap(find.text(_label('mobile.reviewVerification')));
      await t.pumpAndSettle();
      expect(find.byType(BottomSheet), findsOneWidget);
      await t.tap(find.text(_label('notifications.boxes.$box')).last);
      await t.pumpAndSettle();
      expect(current(), box);
      await t.tap(find.text(_label('mobile.reviewVerification')));
      await t.pumpAndSettle();
      expect(current(), isNull);
    }
    expect(f.calls.where((r) => r.path.endsWith('/read-all')), isEmpty);
  });

  testWidgets(
    'file types use the final extension or a MIME fallback and never treat a bare name as an extension',
    (t) async {
      ResourceFile file(String title, String mime) => ResourceFile(
        id: 'test',
        displayName: title,
        mimeType: mime,
        sha256: 'a' * 64,
        sizeBytes: 5,
      );
      final files = [
        file('lecture.PDF', 'application/octet-stream'),
        file(
          'lecture',
          'application/vnd.openxmlformats-officedocument.presentationml.presentation',
        ),
        file('data.tar.gz', 'application/gzip'),
        file('Exam', 'text/markdown'),
        file('no extension', 'application/octet-stream'),
      ];
      expect(files.map(ShFileThumb.extension), ['pdf', 'pptx', 'gz', 'md', '']);
      await t.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Row(
              children: [
                for (final f in files) ShFileThumb([f]),
              ],
            ),
          ),
        ),
      );
      expect(t.getSize(find.byType(ShFileThumb).first), const Size.square(34));
      expect(find.text('PPTX'), findsOneWidget);
      expect(shIcon(ShIconName.fileText), findsOneWidget);
    },
  );
}
