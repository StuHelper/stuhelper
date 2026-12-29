import 'dart:convert';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart' show AppRouteMeta;
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/catalog/catalog.dart';

import 'mobile_fixture.dart';
import 'transport.dart';

String label(String key) => dictionaries[const Locale('en', 'US')]![key]!;

Future<void> tap(WidgetTester t, Finder target) async {
  await t.ensureVisible(target);
  await t.pumpAndSettle();
  await t.tap(target);
  await t.pumpAndSettle();
}

class _InboxFixture extends MobileFixture {
  @override
  ResponseBody handle(RequestOptions o) {
    if (o.path.endsWith('/notifications/read-all') || o.method == 'DELETE') {
      calls.add(o);
      unread = 0;
      return response(count);
    }
    return super.handle(o);
  }
}

class _PreviewFixture extends MobileFixture {
  @override
  ResponseBody handle(RequestOptions o) {
    if (o.path.contains('/images/')) {
      calls.add(o);
      return response({}, status: 503, cache: 'no-store');
    }
    return super.handle(o);
  }
}

void main() {
  testWidgets('preselected choices keep their label above the field', (
    t,
  ) async {
    await t.pumpWidget(
      MaterialApp(
        theme: lightTheme,
        home: Scaffold(
          body: Choice('Scope', 'all', const {
            'all': 'All',
            'mine': 'Mine',
          }, (_) {}),
        ),
      ),
    );
    expect(find.text('All'), findsOneWidget);
    final label = find.text('Scope');
    expect(label.hitTestable(), findsOneWidget);
    expect(
      t.getRect(label).bottom + 5,
      t.getRect(find.byType(DropdownButtonFormField<String>)).top,
    );
  });

  test('byte units change only at binary thresholds', () {
    expect(formatBytes(0), '0 B');
    expect(formatBytes(1023), '1023 B');
    expect(formatBytes(1024), '1 KB');
    expect(formatBytes(1536), '1.5 KB');
    expect(formatBytes(15728640), '15.0 MB');
    expect(formatBytes(1 << 30), '1.00 GB');
  });

  testWidgets(
    'consent label and request contain exactly the pending documents and versions',
    (t) async {
      final f = MobileFixture(consent: true, multipleDocuments: true);
      await f.mount(t);
      final title =
          t.widget<CheckboxListTile>(find.byType(CheckboxListTile)).title!
              as Text;
      expect(title.data, contains('Terms'));
      expect(title.data, contains(label('consent.documents.privacy')));
      expect(title.data, contains('v1'));
      expect(title.data, contains('v2'));
      expect(title.data, isNot(contains('Community guide')));
      expect(title.data, isNot(contains('v3')));
      expect(find.text('Community guide'), findsOneWidget);
      await tap(t, find.byType(Checkbox));
      await tap(t, find.text(label('consent.submit')));
      final accepted = f.calls.singleWhere(
        (o) => o.path.endsWith('/consents') && o.method == 'POST',
      );
      expect(accepted.data, {
        'documents': [
          {'document_key': 'terms', 'version': 'v1'},
          {'document_key': 'privacy', 'version': 'v2'},
        ],
      });
      expect(f.router(t).state.uri.path, '/campus');
    },
  );

  testWidgets('a null extension login does not suppress the disabled message', (
    t,
  ) async {
    final f = MobileFixture(guest: true)..capabilities.remove('auth.local');
    await f.mount(
      t,
      extensions: [
        StuHelperNativeExtension(id: 'sample', loginBuilder: (_) => null),
      ],
    );
    f.router(t).go('/auth');
    await t.pumpAndSettle();
    expect(find.text(label('notFound.disabled')), findsOneWidget);
    expect(find.byType(TextFormField), findsNothing);
  });

  testWidgets(
    'the fifth compose action is visible, usable, and leaves the dock behind',
    (t) async {
      final f = MobileFixture();
      final ext = StuHelperNativeExtension(
        id: 'sample',
        routes: {
          for (final key in ['first', 'second'])
            key: AppRouteMeta(
              titleKey: 'common.choose',
              view: (_) => Text(key),
            ),
        },
        entries: [
          for (final slot in [
            MobileSlot.composeActions,
            MobileSlot.homeServices,
          ]) ...[
            NativeSlotEntry(
              slot: slot,
              route: 'second',
              icon: MobileIcon.shield,
              order: 20,
            ),
            NativeSlotEntry(
              slot: slot,
              route: 'first',
              icon: MobileIcon.link,
              order: 10,
            ),
          ],
        ],
      );
      await f.mount(t, extensions: [ext]);
      expect(
        t
            .widget<ShQuickRail>(find.byType(ShQuickRail))
            .items
            .map((v) => v.icon)
            .take(2),
        [ShIconName.link2, ShIconName.shield],
      );
      expect(find.byType(ShBadge), findsOneWidget);
      expect(find.byKey(const ValueKey('compose')), findsOneWidget);
      final plus = find
          .ancestor(
            of: shIcon(ShIconName.plus),
            matching: find.byType(Container),
          )
          .first;
      expect(t.getSize(plus), const Size(40, 28));
      await tapKey(t, 'compose');
      expect(
        find.descendant(
          of: find.byType(BottomSheet),
          matching: find.byType(ShMatteCard),
        ),
        findsNWidgets(5),
      );
      await tap(
        t,
        find.descendant(
          of: find.byType(BottomSheet),
          matching: shIcon(ShIconName.shield),
        ),
      );
      expect(f.router(t).state.uri.path, '/second');
      expect(find.byKey(const ValueKey('compose')), findsNothing);
    },
  );

  testWidgets(
    'study uses a compact header and never renders internal course codes',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(430, 932);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      final f = MobileFixture();
      await f.mount(t);
      await tapKey(t, 'tab-study');
      expect(
        t.getTopLeft(find.byType(CourseCard).first).dy,
        lessThanOrEqualTo(210),
      );
      expect(find.textContaining('1234567890'), findsNothing);
      expect(find.text('MATH 101'), findsOneWidget);
      expect(find.text(label('browse.levelRecommended')), findsWidgets);
      await tapKey(t, 'tab-me');
      expect(find.textContaining('1234567890'), findsNothing);
      expect(find.text('Linear Algebra'), findsOneWidget);
    },
  );

  testWidgets(
    'preferences deep link opens once, cancellation never deletes, confirmation deletes once',
    (t) async {
      final f = _InboxFixture();
      await f.mount(t);
      f.router(t).go('/notifications?section=preferences');
      await t.pumpAndSettle();
      expect(find.byType(BottomSheet), findsOneWidget);
      expect(find.byType(SwitchListTile), findsNWidgets(2));
      await tap(t, find.byTooltip(label('common.close')));
      expect(find.byType(BottomSheet), findsNothing);
      for (final action in ['common.cancel', 'common.confirm']) {
        await tap(t, shIcon(ShIconName.ellipsis));
        await tap(t, find.text(label('notifications.delete')));
        expect(find.byType(AlertDialog), findsOneWidget);
        expect(f.calls.where((o) => o.method == 'DELETE'), isEmpty);
        await tap(t, find.text(label(action)));
      }
      final deletion = f.calls.singleWhere((o) => o.method == 'DELETE');
      expect(deletion.path, endsWith('/notifications/$sampleId'));
      expect(deletion.headers['Idempotency-Key'], isNotEmpty);
      expect(
        f.calls.where((o) => o.path.endsWith('/preferences')),
        hasLength(1),
      );
    },
  );

  testWidgets('read all respects the selected notification box', (t) async {
    final f = _InboxFixture();
    await f.mount(t);
    f.router(t).go('/notifications?box=interaction');
    await t.pumpAndSettle();
    await tap(t, find.text(label('notifications.markRead')));
    final receipt = f.calls.singleWhere(
      (o) => o.path.endsWith('/notifications/read-all'),
    );
    expect(jsonDecode(receipt.data as String), {'box': 'interaction'});
    expect(f.session.unreadCount.value, 0);
  });

  testWidgets(
    'profile tabs stay pinned above full-width rows without a frame',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      await tapKey(t, 'tab-me');
      final tabs = find.byType(ShTabBar);
      for (final tab in ['favorites', 'published', 'drafts']) {
        final tabBar = t.widget<ShTabBar>(tabs);
        if (tabBar.value != tab) {
          await tap(
            t,
            find.descendant(of: tabs, matching: find.text(tabBar.items[tab]!)),
          );
        }
        expect(t.widget<ShTabBar>(tabs).value, tab);
        final frame = find.ancestor(
          of: tabs,
          matching: find.byType(DecoratedSliver),
        );
        expect(frame, findsNothing);
        final header = find.ancestor(
          of: tabs,
          matching: find.byType(PinnedHeaderSliver),
        );
        expect(header, findsOneWidget);
        expect(
          find.descendant(of: header, matching: find.byType(ShHairline)),
          findsOneWidget,
        );
        if (tab != 'favorites') {
          final rows = find.byType(ShSectionGroup).first;
          expect(
            t.getRect(rows).top - t.getRect(tabs).bottom,
            ShSharedTokens.spaceItem + .5,
          );
        }
      }
    },
  );

  testWidgets(
    'theme and language apply directly, logout cancellation keeps the account',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      f.router(t).go('/settings');
      await t.pumpAndSettle();
      await tap(t, find.byType(ShSelectRow<ThemeMode>));
      await tap(t, find.text(label('account.menu.themeDark')).last);
      expect(f.session.theme.value, ThemeMode.dark);
      await tap(t, find.text(label('auth.logout')));
      await tap(t, find.text(label('common.cancel')));
      expect(f.session.member, isTrue);
      expect(f.calls.where((o) => o.path.endsWith('/tokens/revoke')), isEmpty);
      await tap(t, find.byType(ShSelectRow<Locale>));
      const next = Locale('fr', 'FR');
      await tap(t, find.text(nativeLanguageNames[next]!));
      expect(f.session.locale.value, next);
    },
  );
  for (final n in [1, 2, 3]) {
    testWidgets(
      'a failed $n-image preview keeps its RTL grid at 150% text scale',
      (t) async {
        t.view.devicePixelRatio = 1;
        t.view.physicalSize = const Size(320, 760);
        t.platformDispatcher.textScaleFactorTestValue = 1.5;
        addTearDown(t.view.resetDevicePixelRatio);
        addTearDown(t.view.resetPhysicalSize);
        addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
        final f = _PreviewFixture()..postImages = n;
        await f.mount(
          t,
          locale: const Locale('ar', 'EG'),
          mode: ThemeMode.dark,
        );
        await tapKey(t, 'tab-square');
        final cover = find.byType(ScopedPreview);
        expect(cover, findsOneWidget);
        expect(
          find.ancestor(
            of: cover,
            matching: find.byType(ProtectedContentScope),
          ),
          findsWidgets,
        );
        expect(t.getSize(cover).aspectRatio, inInclusiveRange(.75, 4 / 3));
        expect(f.calls.where((o) => o.path.contains('/images/')), hasLength(2));
        expect(
          find.text(t.element(cover).tr('mobile.photos', {'count': n})),
          findsOneWidget,
        );
        // The full community list still supports all three inline previews.
        final before = f.calls.length;
        f.router(t).go('/community?school=east');
        await t.pumpAndSettle();
        final previews = find.byType(ScopedPreview);
        expect(previews, findsNWidgets(n));
        expect(
          f.calls.skip(before).where((o) => o.path.contains('/images/')),
          hasLength(n),
        );
        final size = t.getSize(previews.first);
        if (n == 1) {
          expect(size.height, lessThanOrEqualTo(210));
          expect(size.aspectRatio, closeTo(1.6, .01));
        } else {
          expect(size.aspectRatio, closeTo(1, .01));
          expect(
            t.getTopLeft(previews.first).dx,
            greaterThan(t.getTopLeft(previews.last).dx),
          );
          expect(
            t.getTopLeft(previews.first).dy,
            t.getTopLeft(previews.last).dy,
          );
        }
        expect(t.takeException(), isNull);
        expect(find.text('Study group'), findsOneWidget);
        final body = t.widget<Text>(find.textContaining('Meet in room'));
        expect(body.textDirection, TextDirection.ltr);
        expect(body.textAlign, TextAlign.end);
      },
    );
  }

  testWidgets(
    'profile slot summary is built only inside active protected content',
    (t) async {
      final f = MobileFixture();
      final ext = StuHelperNativeExtension(
        id: 'sample',
        routes: {
          'summary': AppRouteMeta(
            titleKey: 'common.choose',
            view: (_) => const SizedBox.shrink(),
          ),
        },
        entries: [
          NativeSlotEntry(
            slot: MobileSlot.profileIdentity,
            route: 'summary',
            icon: MobileIcon.identity,
            order: 10,
            subtitleKey: 'common.language',
            badgeKey: 'common.confirm',
            status: NativeSlotStatus.verified,
            summaryBuilder: (_) => const Text('Private summary'),
          ),
        ],
      );
      await f.mount(t, extensions: [ext]);
      expect(find.text('Private summary', skipOffstage: false), findsNothing);
      await tapKey(t, 'tab-me');
      expect(
        find.descendant(
          of: find.byType(ProtectedContentScope),
          matching: find.text('Private summary'),
        ),
        findsOneWidget,
      );
      f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pumpAndSettle();
      expect(find.text('Private summary', skipOffstage: false), findsNothing);
    },
  );

  testWidgets(
    'a filter drawer cannot apply its previous school after a switch',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      await tapKey(t, 'tab-square');
      await tap(t, shIcon(ShIconName.slidersHorizontal));
      expect(find.byType(BottomSheet), findsOneWidget);
      await f.session.chooseSchool('west');
      await t.pumpAndSettle();
      expect(find.byType(BottomSheet), findsNothing);
      expect(f.session.http.school, 'west');
      expect(
        f.calls.where((o) => o.path.endsWith('/west/community/posts')),
        isNotEmpty,
      );
    },
  );
}
