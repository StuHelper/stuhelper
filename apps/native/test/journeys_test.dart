import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart' show ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/catalog/teacher_actions.dart';
import 'package:stuhelper_native/features/feedback/tickets.dart';
import 'package:stuhelper_native/features/notifications/inbox.dart';
import 'package:stuhelper_native/features/resources/resources.dart';
import 'package:stuhelper_native/features/reviews/reviews.dart';
import 'package:stuhelper_native/platform/file_bridge.dart';

import 'transport.dart';
import 'mobile_fixture.dart';

const stamp = '2026-06-12T10:00:00Z';
const id = '01944000-0000-7000-8000-000000000001';
final en = dictionaries[const Locale('en', 'US')]!;
String label(String key) => en[key] ?? key;

Future<void> mount(
  WidgetTester tester,
  SessionController s,
  String name, {
  WidgetBuilder? view,
  String query = 'school=east',
  Map<String, WidgetBuilder> destinations = const {},
  List<StuHelperNativeExtension> extensions = const [],
}) async {
  final router = GoRouter(
    initialLocation: '/$name?$query',
    routes: [
      GoRoute(
        path: '/$name',
        builder: (c, _) => Scaffold(
          body: CustomScrollView(
            slivers: [
              if (view == null && routes[name]!.sliver)
                routes[name]!.view(c)
              else
                box((view ?? routes[name]!.view)(c)),
            ],
          ),
        ),
      ),
      for (final e in destinations.entries)
        GoRoute(
          path: '/${e.key}',
          builder: (c, _) => Scaffold(
            body: CustomScrollView(
              slivers: [
                if (routes[e.key]?.sliver == true)
                  e.value(c)
                else
                  box(e.value(c)),
              ],
            ),
          ),
        ),
      GoRoute(
        path: '/compare',
        builder: (c, state) => Text(state.uri.queryParameters['id']!),
      ),
    ],
  );
  addTearDown(router.dispose);
  await tester.pumpWidget(
    AppScope(
      session: s,
      extensions: extensions,
      child: MaterialApp.router(
        locale: const Locale('en', 'US'),
        supportedLocales: dictionaries.keys,
        localizationsDelegates: const [
          StuHelperLocalizationsDelegate(),
          ...GlobalMaterialLocalizations.delegates,
        ],
        routerConfig: router,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> tap(WidgetTester t, Finder finder) async {
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  await t.tap(finder);
  await t.pumpAndSettle();
}

class _Documents extends TemporaryFiles {
  final data = <int>[];
  @override
  Future<void> open(
    Stream<Uint8List> stream,
    String mime, {
    required DeliveryPurpose purpose,
    required UserExport userAction,
  }) async {
    expect(purpose, DeliveryPurpose.explicitExport);
    expect(userAction.available, isTrue);
    await for (final chunk in stream) {
      data.addAll(chunk);
    }
  }
}

Notification notice(
  String kind, {
  String code = '',
  String title = 'future.item',
  String status = 'accessible',
  String? school = 'west',
}) => Notification.fromJson({
  'id': id,
  'actor_count': 1,
  'created_at': stamp,
  'updated_at': stamp,
  'box': 'future',
  'kind': 'new',
  'source_module': 'example',
  'target_id': id,
  'target_kind': kind,
  'target_code': code,
  'target_title': 'Example',
  'target_status': status,
  'title_key': title,
  'read_at': null,
  'reason_code': '',
  'params': {'school': ?school},
});

Map<String, Object> grant(List<String> scopes) => {
  'app_id': 'app',
  'grant_id': id,
  'client_id': 'client',
  'app_state': 'active',
  'created_at': stamp,
  'updated_at': stamp,
  'description': 'Demo',
  'name': 'Test App',
  'homepage_url': '',
  'scopes': scopes,
};

void main() {
  test('mobile slot names, ownership, duplicated and missing targets', () {
    expect(MobileSlot.values.map((v) => v.value), [
      'home.services',
      'square.sections',
      'groups.directory',
      'compose.actions',
      'schedule.actions',
      'me.summary',
      'profile.identity',
      'profile.services',
      'settings.sections',
    ]);
    expect(routes.keys, containsAll(['developerApps', ...roots]));
    for (final key in [
      'auth',
      'consent',
      'legalReading',
      'triage',
      'notifications',
      'editor',
      'publish',
      'upload',
    ]) {
      expect(routes[key]!.sensitive, isTrue);
    }
    const entry = NativeSlotEntry(
      slot: MobileSlot.homeServices,
      route: 'sample',
      icon: MobileIcon.school,
      order: 1,
    );
    expect(
      () => registerRoutes([
        const StuHelperNativeExtension(id: 'test', entries: [entry]),
      ]),
      throwsStateError,
    );
    expect(
      () => registerRoutes([
        StuHelperNativeExtension(id: 'test', routes: {'me': routes['campus']!}),
      ]),
      throwsStateError,
    );
    expect(
      () => registerRoutes([
        StuHelperNativeExtension(
          id: 'test',
          routes: {'sample': routes['campus']!},
          entries: const [entry, entry],
        ),
      ]),
      throwsStateError,
    );
  });

  testWidgets(
    'school changes discard retained details without revoking the session',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      final s = f.session;
      final auth = s.http.access;
      final old = s.schoolEpoch;
      final epoch = s.sessionEpoch;
      expect(f.calls.where((o) => o.path.endsWith('/profile/me')), isEmpty);
      await tap(t, find.text('A · 302'));
      final router = f.router(t);
      Future<void> back(String route, String root) async {
        expect(router.state.uri.path, route);
        expect(find.byType(StatefulNavigationShell), findsNothing);
        router.pop();
        await t.pumpAndSettle();
        expect(router.state.uri.path, root);
      }

      expect(router.state.uri.queryParameters['code'], '1234567890');
      await back('/subject', '/campus');
      await tapKey(t, 'tab-study');
      await tap(t, find.text('Linear Algebra').first);
      await back('/subject', '/study');
      await tapKey(t, 'tab-square');
      await tap(t, find.text('Study group'));
      await back('/post', '/square');
      await tapKey(t, 'tab-study');
      expect(router.state.uri.path, '/study');
      await t.drag(find.byType(CustomScrollView), const Offset(0, -460));
      await t.pumpAndSettle();
      final scroll = t
          .widget<CustomScrollView>(find.byType(CustomScrollView))
          .controller!;
      expect(scroll.offset, greaterThan(0));
      await tapKey(t, 'tab-study');
      expect(scroll.offset, 0);
      s.remember('schedule', {'school': 'east'}, scoped: true);
      expect(s.http.cacheSize, greaterThan(0));
      unawaited(router.push<void>('/subject?school=east&code=1234567890'));
      await t.pumpAndSettle();
      await s.chooseSchool('west');
      expect(s.http.cacheSize, 0);
      expect(s.pendingIntent, isNull);
      expect(s.sessionEpoch, epoch);
      expect(s.schoolEpoch, old + 1);
      expect(s.http.access, auth);
      expect(f.vault.value, isNotNull);
      await t.pumpAndSettle();
      for (final branch in ['campus', 'square', 'study']) {
        await tapKey(t, 'tab-$branch');
        expect(f.router(t).state.uri.path, '/$branch');
      }
      expect(
        f.calls.any(
          (o) =>
              o.path.endsWith('/west/courses') &&
              o.headers['Authorization'] == 'Bearer $auth',
        ),
        isTrue,
      );
    },
  );

  testWidgets(
    'dismissed school picker reopens for each scoped action and resumes only the last one',
    (t) async {
      final f = MobileFixture(school: null);
      await f.mount(t);
      final picker = find.byType(ShSchoolPickerSheet);
      Future<void> dismiss() async {
        expect(picker, findsOneWidget);
        await t.tapAt(const Offset(10, 10));
        await t.pumpAndSettle();
        expect(picker, findsNothing);
        expect(f.session.pendingIntent, isNull);
        expect(f.router(t).canPop(), isFalse);
      }

      await dismiss();
      f.session.navigation.value++;
      await t.pumpAndSettle();
      expect(picker, findsNothing);
      await tap(t, shIcon(ShIconName.arrowLeftRight));
      expect(f.session.pendingIntent?.route, 'compare');
      await dismiss();
      f.router(t).go('/groups');
      await t.pumpAndSettle();
      expect(f.session.pendingIntent?.route, 'groups');
      await dismiss();
      for (final (route, key) in const [
        ('publish', 'compose.post'),
        ('editor', 'compose.review'),
        ('upload', 'compose.resource'),
      ]) {
        await tapKey(t, 'compose');
        await tap(t, find.text(label(key)));
        expect(f.session.pendingIntent?.route, route);
        await dismiss();
      }
      await tap(t, shIcon(ShIconName.usersRound));
      expect(picker, findsOneWidget);
      await tap(t, find.text('WEST University'));
      expect(f.router(t).state.uri.toString(), '/groups?school=west');
      expect(f.session.pendingIntent, isNull);
    },
  );

  testWidgets(
    'protected destination survives login, consent and first choice exactly once',
    (t) async {
      final f = MobileFixture(guest: true, school: null, consent: true);
      await f.mount(t);
      final s = f.session;
      expect(f.calls.any((r) => r.path.contains('/notifications')), isFalse);
      f
          .router(t)
          .go(
            '/courses?tab=courses&token=secret&url=https%3A%2F%2Fexample.org',
          );
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.path, '/auth');
      expect(s.pendingIntent!.params, {'tab': 'courses'});
      final login = s.local('test', 'test');
      await t.pumpAndSettle();
      await login;
      expect(f.router(t).state.uri.path, '/consent');
      await tap(t, find.byType(Checkbox));
      await tap(t, find.text(label('consent.submit')));
      expect(find.byType(ShSchoolPickerSheet), findsOneWidget);
      await t.enterText(find.byType(TextField), 'west');
      await t.pumpAndSettle();
      expect(find.text('EAST University'), findsNothing);
      await tap(t, find.text('WEST University'));
      expect(f.router(t).state.uri.path, '/courses');
      expect(f.router(t).state.uri.queryParameters, {
        'school': 'west',
        'tab': 'courses',
      });
      expect(s.pendingIntent, isNull);
      expect(f.calls.where((o) => o.method == 'PATCH'), isEmpty);
      f.router(t).go('/campus');
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.path, '/campus');
    },
  );

  testWidgets('cancelled login cannot resurrect a previous navigation', (
    t,
  ) async {
    final f = MobileFixture(guest: true);
    await f.mount(t);
    await tap(t, find.text(label('mobile.allTools')));
    await tap(
      t,
      find.descendant(
        of: find.byType(BottomSheet),
        matching: shIcon(ShIconName.inbox),
      ),
    );
    expect(f.session.pendingIntent?.route, 'notifications');
    f.router(t).pop();
    await t.pumpAndSettle();
    expect(f.session.pendingIntent, isNull);
    expect(f.calls.where((r) => r.path.contains('/notifications')), isEmpty);
  });

  testWidgets(
    'school preference is explicit and uses the current profile revision',
    (t) async {
      final f = MobileFixture(school: null)..preferred = 'west';
      await f.mount(t);
      expect(f.session.http.school, 'west');
      await tap(t, find.text('WEST U'));
      await tap(
        t,
        find.byTooltip("${label('home.makeDefault')} · EAST University"),
      );
      expect(f.session.http.school, 'east');
      expect(f.calls.singleWhere((o) => o.method == 'PATCH').data, {
        'expected_revision': 4,
        'preferred_school': 'east',
      });
    },
  );

  testWidgets(
    'one unread source, root inbox, receipt and developer application status',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      final s = f.session;
      expect(s.unreadCount.value, 3);
      expect(find.byType(ShBadge), findsOneWidget);
      expect(
        f.calls.where((r) => r.path.endsWith('unread-count')),
        hasLength(1),
      );
      for (final name in ['study', 'square', 'me']) {
        await tapKey(t, 'tab-$name');
        expect(
          find.byType(ShBadge),
          name == 'study' ? findsNothing : findsOneWidget,
        );
      }
      await tap(t, find.byType(ShBell));
      expect(find.byKey(const ValueKey('tab-me')), findsNothing);
      await tap(t, find.textContaining('Campus Notes'));
      expect(s.unreadCount.value, 0);
      expect(f.calls.where((o) => o.path.endsWith('/read')), hasLength(1));
      expect(f.router(t).state.uri.path, '/developerApps');
      expect(find.text(label('openPlatform.developers.empty')), findsOneWidget);
      expect(
        f.calls.where((o) => o.path.endsWith('unread-count')),
        hasLength(2), // Startup and one fresh read on opening the inbox.
      );
      f.router(t).go('/campus');
      await t.pumpAndSettle();
      expect(
        find.text(
          label('notifications.unreadCount').replaceAll('{count}', '3'),
        ),
        findsNothing,
      );
    },
  );

  testWidgets(
    'closure and unavailable publishing hide compose, disabled notifications never load',
    (t) async {
      final f = MobileFixture(closing: true)
        ..capabilities.remove('notifications');
      await f.mount(t);
      expect(find.byKey(const ValueKey('compose')), findsNothing);
      expect(shIcon(ShIconName.bell), findsNothing);
      expect(f.calls.where((o) => o.path.contains('/notifications')), isEmpty);
      final widths = roots
          .map((k) => t.getSize(find.byKey(ValueKey('tab-$k'))).width)
          .toSet();
      expect(widths, hasLength(1));
      expect(routes['editor']!.allows(f.session), isFalse);
      await tapKey(t, 'tab-me');
      expect(f.calls.any((o) => o.path.contains('/moderation/')), isFalse);
    },
  );

  testWidgets(
    'moderation count clears on background, denial, revoked grants and logout',
    (t) async {
      final f = MobileFixture(moderator: true);
      await f.mount(t);
      final s = f.session;
      await tapKey(t, 'tab-me');
      final summary = shIcon(ShIconName.clipboardCheck);
      String caption() => t
          .widget<ShCompactRow>(
            find.ancestor(of: summary, matching: find.byType(ShCompactRow)),
          )
          .caption;
      expect(caption(), isNotEmpty);
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pumpAndSettle();
      expect(caption(), isEmpty);
      s.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      expect(caption(), isNotEmpty);
      f.summaryStatus = 403;
      final denial = expectLater(
        s.api.moderationSummary(),
        throwsA(predicate((e) => statusOf(e) == 403)),
      );
      await t.pumpAndSettle();
      await denial;
      expect(s.unreadCount.value, 3);
      expect(caption(), isEmpty);
      f.moderator = false;
      final check = s.recheck();
      await t.pumpAndSettle();
      await check;
      expect(summary, findsNothing);
      s.unreadCount.value = 4;
      final logout = s.logout();
      expect(s.unreadCount.value, isNull);
      await t.pumpAndSettle();
      await logout;
      expect(s.user, isNull);
    },
  );

  testWidgets(
    'empty future still displays finished lessons; unavailable does not imply empty',
    (t) async {
      final f = MobileFixture()..dayState = 'empty';
      await f.mount(t);
      expect(find.text('A · 302'), findsOneWidget);
      expect(find.text(label('schedule.noUpcoming')), findsOneWidget);
      f.dayState = 'unavailable';
      f.session.homeRefresh.value++;
      await t.pumpAndSettle();
      expect(find.text(label('schedule.nextUnavailable')), findsOneWidget);
      expect(find.text('A · 302'), findsNothing);
    },
  );

  testWidgets(
    'disabled content capabilities leave the other destinations evenly spaced',
    (t) async {
      final f = MobileFixture()..capabilities = ['catalog', 'groups'];
      await f.mount(t);
      expect(find.byKey(const ValueKey('compose')), findsNothing);
      final sizes = roots.map(
        (name) => t.getSize(find.byKey(ValueKey('tab-$name'))).width,
      );
      expect(sizes.toSet(), hasLength(1));
      await tapKey(t, 'tab-square');
      expect(find.text(label('groups.title')), findsOneWidget);
      expect(f.calls.any((r) => r.path.contains('/community/')), isFalse);
      expect(f.calls.any((r) => r.path.contains('/notifications')), isFalse);
    },
  );

  testWidgets(
    'compose opens the root subject picker, preserves study and returns to it',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      await tapKey(t, 'tab-study');
      await t.enterText(find.byType(TextField), 'algebra');
      await t.testTextInput.receiveAction(TextInputAction.search);
      await t.pumpAndSettle();
      await tapKey(t, 'compose');
      await tap(t, shIcon(ShIconName.penLine));
      expect(f.router(t).state.uri.path, '/editor');
      expect(find.byKey(const ValueKey('tab-study')), findsNothing);
      expect(find.text('Linear Algebra'), findsWidgets);
      f.router(t).pop();
      await t.pumpAndSettle();
      expect(find.text('algebra'), findsOneWidget);
      await t.enterText(find.byType(TextField), '1234567890');
      await t.testTextInput.receiveAction(TextInputAction.search);
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.path, '/subject');
      expect(f.router(t).state.uri.queryParameters['code'], '1234567890');
    },
  );

  testWidgets(
    'slot target requires its own grant and a sensitive route hides the dock',
    (t) async {
      final f = MobileFixture();
      final extension = StuHelperNativeExtension(
        id: 'sample',
        routes: {
          'sample': AppRouteMeta(
            titleKey: 'common.confirm',
            sensitive: true,
            capability: 'catalog',
            view: (c) => Text('Mode ${c.param('mode')}'),
          ),
          'restricted': AppRouteMeta(
            titleKey: 'common.cancel',
            permission: 'moderation.decide',
            view: (_) => const Text('Restricted'),
          ),
        },
        entries: const [
          NativeSlotEntry(
            slot: MobileSlot.composeActions,
            route: 'sample',
            order: 1,
            params: {'mode': 'select'},
            icon: MobileIcon.link,
          ),
          NativeSlotEntry(
            slot: MobileSlot.profileServices,
            route: 'restricted',
            order: 1,
            icon: MobileIcon.shield,
          ),
        ],
      );
      await f.mount(t, extensions: [extension]);
      await tapKey(t, 'tab-me');
      expect(shIcon(ShIconName.shield), findsNothing);
      await tapKey(t, 'compose');
      expect(
        find.descendant(
          of: find.byType(BottomSheet),
          matching: find.byType(ShMatteCard),
        ),
        findsNWidgets(4),
      );
      await tap(t, shIcon(ShIconName.link2));
      expect(find.text('Mode select'), findsOneWidget);
      expect(find.byKey(const ValueKey('tab-me')), findsNothing);
      f.router(t).pop();
      await t.pumpAndSettle();
      expect(find.text('@synthetic'), findsOneWidget);
    },
  );

  testWidgets(
    'square exposes one global search and offers clear only with input',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      await tapKey(t, 'tab-square');
      expect(find.byType(ShSearchField), findsNothing);
      await tap(t, find.byTooltip(label('common.search')));
      expect(f.router(t).state.uri.path, '/search');
      final input = find.byType(TextField);
      final clear = find.byTooltip(label('common.clearSearch'));
      expect(
        t.widget<TextField>(input).decoration?.hintText,
        label('search.placeholderShort'),
      );
      expect(clear, findsNothing);
      await t.enterText(input, 'Notes');
      await t.pumpAndSettle();
      await tap(t, clear);
      expect(t.widget<TextField>(input).controller!.text, isEmpty);
      expect(clear, findsNothing);
    },
  );

  testWidgets(
    'without legal, settings omit the whole group and direct reading is disabled',
    (t) async {
      final f = MobileFixture()..capabilities.remove('legal');
      await f.mount(t);
      final router = f.router(t);
      router.go('/settings');
      await t.pumpAndSettle();
      expect(find.text(label('me.appearanceLanguage')), findsOneWidget);
      expect(find.text(label('me.legalPrivacy')), findsNothing);
      expect(find.text(label('consent.documents.privacy')), findsNothing);
      expect(find.text(label('privacy.agreements')), findsNothing);
      router.go('/legalReading?slug=privacy');
      await t.pumpAndSettle();
      expect(find.text(label('notFound.disabled')), findsOneWidget);
      expect(f.calls.where((r) => r.path.contains('/legal/')), isEmpty);
    },
  );

  testWidgets(
    'guest settings expose language and legal reading without account services',
    (t) async {
      final f = MobileFixture(guest: true);
      await f.mount(t);
      await tapKey(t, 'tab-me');
      await tap(t, shIcon(ShIconName.settings));
      expect(find.text(label('consent.documents.privacy')), findsOneWidget);
      final languages = t.widget<ShSelectRow<Locale>>(
        find.byType(ShSelectRow<Locale>),
      );
      expect(languages.options.keys, dictionaries.keys);
      expect(languages.options[const Locale('en', 'US')], 'English');
      expect(find.byType(ShSelectRow<ThemeMode>), findsOneWidget);
      expect(find.text(label('auth.login')), findsOneWidget);
      expect(find.text(label('openPlatform.developers.title')), findsNothing);
      expect(
        f.calls.any(
          (r) =>
              r.path.contains('/profile/') || r.path.contains('/notifications'),
        ),
        isFalse,
      );
    },
  );

  testWidgets('large pages build only rows near the viewport', (t) async {
    var built = 0;
    final s = controller(Transport((_) => throw StateError('no request')));
    await mount(
      t,
      s,
      'reviewVotes',
      view: (c) => SizedBox(
        height: 400,
        child: CustomScrollView(
          slivers: [
            Pages<int>(
              (_) async => (items: List.generate(1000, (i) => i), next: null),
              (v, _) {
                built++;
                return SizedBox(height: 60, child: Text('$v'));
              },
            ),
          ],
        ),
      ),
    );
    expect(built, lessThan(40));
    expect(find.text('999'), findsNothing);
  });

  testWidgets(
    'an immediate receipt displays a selectable task ID and stays on the same page',
    (tester) async {
      final s = controller(
        Transport((_) => throw StateError('No request lookup')),
      );
      await mount(
        tester,
        s,
        'test',
        view: (c) => Run('Submit', () => showTaskReceipt(c, id)),
      );
      await tap(tester, find.text('Submit'));
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(
        tester.widget<SelectableText>(find.byType(SelectableText)).data,
        id,
      );
      await tap(tester, find.text(label('common.close')));
      expect(find.text('Submit'), findsOneWidget);
    },
  );

  testWidgets(
    'open notification title and future enum values survive the inbox and render a localized fallback',
    (tester) async {
      final n = NotificationPage.fromJson({
        'items': [
          notice('example', code: 'untrusted', status: 'future').toJson(),
        ],
      }).items.single;
      expect(n.toJson()['title_key'], 'future.item');
      final session = controller(Transport((_) => response({})));
      Notification? received;
      final ext = StuHelperNativeExtension(
        id: 'example',
        resolveNotification: (notification) {
          received = notification;
          return null;
        },
      );
      await mount(
        tester,
        session,
        'test',
        extensions: [ext],
        view: (c) {
          expect(notificationAction(c, n), isNull);
          expect(
            notificationAction(
              c,
              Notification.fromJson({
                ...n.toJson(),
                'target_status': 'accessible',
                'target_code': '',
              }),
            ),
            isNull,
          );
          return Text(notificationTitle(c, n));
        },
      );
      expect(received?.titleKey, 'future.item');
      expect(received?.targetKind, 'example');
      expect(received?.targetId, id);
      expect(received?.params.school, 'west');
      expect(received?.targetCode, '');
      expect(find.text(label('notifications.title')), findsOneWidget);
      expect(find.textContaining('future.item'), findsNothing);
    },
  );

  testWidgets(
    'routes account notices without short codes and disables unknown targets',
    (tester) async {
      final session = controller(
        Transport((_) => throw StateError('Unexpected HTTP')),
      );
      const targets = {
        'role_binding': 'campus',
        'account': 'profile',
        'profile': 'profile',
      };
      await mount(
        tester,
        session,
        'test',
        destinations: {
          for (final route in targets.values.toSet())
            route: (c) => Text('Opened $route'),
        },
        view: (c) => StackList([
          for (final kind in targets.keys)
            Tile(kind, onTap: notificationAction(c, notice(kind))),
          Tile(
            'oauth_app',
            onTap: notificationAction(
              c,
              notice('oauth_app', code: 'client', status: 'owner_only'),
            ),
          ),
        ]),
      );
      expect(
        tester.widget<Tile>(find.widgetWithText(Tile, 'oauth_app')).onTap,
        isNull,
      );
      for (final e in targets.entries) {
        await tap(tester, find.text(e.key));
        final destination = find.text('Opened ${e.value}');
        expect(destination, findsOneWidget);
        final router = GoRouter.of(tester.element(destination));
        if (e.value == 'campus') {
          router.go('/test?school=east');
        } else {
          router.pop();
        }
        await tester.pumpAndSettle();
      }
    },
  );

  Future<void> signIn(
    WidgetTester tester,
    SessionController session,
    String capability,
  ) async {
    session.http.access = 'demo';
    await tester.runAsync(session.recheck);
    session.capabilities = [capability];
    expect(session.member, isTrue);
  }

  for (final decision in ['approved', 'rejected']) {
    testWidgets(
      'teacher homepage $decision opens only the projected school and short code',
      (tester) async {
        const code = '2234567890';
        final requests = <Uri>[];
        final session = controller(
          Transport((o) {
            if (o.path.endsWith('/session')) return response(principal());
            requests.add(o.uri);
            if (o.path.endsWith('/catalog/teachers/$code')) {
              return response({
                'school': testSchool('west')
                  ..remove('campuses')
                  ..remove('my_schedule_enabled'),
                'courses': <Object>[],
                'teacher': {
                  'id': id,
                  'short_code': code,
                  'name': 'Teacher',
                  'title': '',
                  'avatar_url': '',
                  'aliases': <String>[],
                  'bio': '',
                  'campus_id': null,
                  'canonical_id': null,
                  'department_id': null,
                  'homepage_url': '',
                  'created_at': stamp,
                  'updated_at': stamp,
                  'revision': 1,
                  'status': 'active',
                },
              });
            }
            return response({
              'can_manage': false,
              'contacts_available': false,
              'contacts_revealed': false,
              'page_visibility': 'hidden',
              'teacher_id': id,
              'teacher_short_code': code,
            });
          }),
        );
        await signIn(tester, session, 'catalog');
        final title = 'teacher_homepage.request_$decision';
        final projected = notice(
          'teacher_homepage',
          title: title,
          code: code,
          school: 'west',
        );
        await mount(
          tester,
          session,
          'test',
          destinations: {'subject': routes['subject']!.view},
          view: (c) {
            // A UUID alone cannot authorize a directory lookup or a school picker.
            expect(
              notificationAction(c, notice('teacher_homepage', title: title)),
              isNull,
            );
            expect(
              notificationAction(
                c,
                notice(
                  'teacher_homepage',
                  title: title,
                  code: code,
                  school: null,
                ),
              ),
              isNull,
            );
            return Tile(
              notificationTitle(c, projected),
              onTap: notificationAction(c, projected),
            );
          },
        );
        await tap(tester, find.text(label('notifications.$title')));
        expect(requests.map((u) => u.path), [
          '/api/v1/catalog/teachers/$code',
          '/api/v1/schools/west/teachers/$code/homepage',
        ]);
        expect(
          find.text(label('teacherHomepage.hiddenNotice')),
          findsOneWidget,
        );
      },
    );
  }

  for (final fromInbox in [true, false]) {
    testWidgets(
      'opens a non-public post via the owner cursor from ${fromInbox ? "notifications" : "my posts"}',
      (tester) async {
        final requests = <Uri>[];
        final session = controller(
          Transport((o) {
            if (o.path.endsWith('/session')) return response(principal());
            if (o.path.endsWith('/community/posts')) {
              return response({'items': <Object>[]});
            }
            requests.add(o.uri);
            if (o.path.endsWith('/community/meta')) {
              return response({
                'allow_anonymous': true,
                'posts_enabled': true,
                'moderation_mode': 'pending',
                'extension_channels': <Object>[],
              });
            }
            if (o.path != '/api/v1/me/posts') {
              return response({'code': 'not_found'}, status: 404);
            }
            if (o.uri.queryParameters['cursor'] == null) {
              return response({'items': <Object>[], 'next_cursor': 'next'});
            }
            return response({
              'items': [
                {
                  'id': id,
                  'short_code': 'P1',
                  'school': 'west',
                  'campus': 'main',
                  'zone': 'square',
                  'channel': 'campus',
                  'title': 'Owned post',
                  'body': 'Post text',
                  'tags': <String>[],
                  'images': <Object>[],
                  'author': null,
                  'anonymous': true,
                  'like_count': 0,
                  'comment_count': 0,
                  'liked': false,
                  'pinned': false,
                  'locked': false,
                  'mine': true,
                  'state': fromInbox ? 'hidden' : 'pending',
                  'revision': 1,
                  'created_at': stamp,
                  'updated_at': stamp,
                },
              ],
            });
          }),
        );
        await signIn(tester, session, 'community');
        await mount(
          tester,
          session,
          'community',
          destinations: {
            'post': routes['post']!.view,
            'publish': routes['publish']!.view,
          },
          view: fromInbox
              ? (c) => Tile(
                  'Notice',
                  onTap: notificationAction(
                    c,
                    notice('community_post', status: 'owner_only', code: 'P1'),
                  ),
                )
              : null,
        );
        if (!fromInbox) {
          await tap(tester, find.byType(ShFilterButton));
          await tap(tester, find.text(label('community.mine')));
          await tap(tester, find.text(label('common.applyFilters')));
          expect(
            requests
                .where((u) => u.path == '/api/v1/me/posts')
                .map((u) => u.queryParameters['cursor']),
            [null, 'next'],
          );
          requests.clear();
        }
        await tap(tester, find.text(fromInbox ? 'Notice' : 'Owned post'));
        expect(requests.map((u) => u.path), [
          '/api/v1/me/posts',
          '/api/v1/me/posts',
        ]);
        expect(requests.map((u) => u.queryParameters['cursor']), [
          null,
          'next',
        ]);
        expect(find.text('Owned post'), findsOneWidget);
        expect(find.text(label('community.comments')), findsNothing);
        expect(
          find.text(label('community.edit')),
          fromInbox ? findsNothing : findsOneWidget,
        );
        if (!fromInbox) {
          requests.clear();
          await tap(tester, find.text(label('community.edit')));
          expect(requests.map((u) => u.path), [
            '/api/v1/me/posts',
            '/api/v1/me/posts',
            '/api/v1/schools/west/community/meta',
          ]);
          expect(
            find.widgetWithText(TextFormField, 'Post text'),
            findsOneWidget,
          );
        }
      },
    );
  }

  testWidgets(
    'OAuth scope revocation uses the displayed grant and an explicit nonempty subset, full revocation omits scopes',
    (tester) async {
      final calls = <Uri>[];
      final scopes = ['profile:read', 'catalog:read', 'schedule:read'];
      final session = controller(
        Transport((o) {
          if (o.path == '/api/v1/auth/session') return response(principal());
          if (o.method == 'DELETE') {
            calls.add(o.uri);
            final removed = o.uri.queryParameters['scopes']?.split(',');
            if (removed == null) {
              scopes.clear();
            } else {
              scopes.removeWhere(removed.contains);
            }
            return response(null, status: 204);
          }
          return response([if (scopes.isNotEmpty) grant(scopes)]);
        }),
      );
      session.http.access = 'test';
      await tester.runAsync(session.recheck);
      expect(session.member, isTrue);
      await mount(tester, session, 'grants');
      expect(find.text('Test App'), findsOneWidget);
      await tap(tester, find.text('profile:read'));
      await tap(
        tester,
        find.text(label('openPlatform.authorizedApps.partial')),
      );
      expect(calls, isEmpty);
      await tap(tester, find.text(label('common.confirm')));
      expect(calls.single.path, '/api/v1/me/oauth-grants/app');
      expect(calls.single.queryParameters, {
        'grant_id': id,
        'scopes': 'profile:read',
      });
      expect(find.text('profile:read'), findsNothing);
      expect(find.byType(CheckboxListTile), findsNWidgets(2));
      await tap(tester, find.text('catalog:read'));
      await tap(
        tester,
        find.text(label('openPlatform.authorizedApps.partial')),
      );
      await tap(tester, find.text(label('common.confirm')));
      expect(calls, hasLength(2));
      expect(calls.last.queryParameters, {
        'grant_id': id,
        'scopes': 'catalog:read',
      });
      expect(find.text('catalog:read'), findsNothing);
      expect(find.text('schedule:read'), findsOneWidget);
      await tap(tester, find.text(label('openPlatform.authorizedApps.revoke')));
      await tap(tester, find.text(label('common.confirm')));
      expect(calls.last.queryParameters, {'grant_id': id});
    },
  );

  testWidgets(
    'clears a successful subset before reload and prunes external changes on the same card',
    (tester) async {
      final calls = <Uri>[];
      final session = controller(
        Transport((o) {
          if (o.path == '/api/v1/auth/session') return response(principal());
          calls.add(o.uri);
          return response(null, status: 204);
        }),
      );
      final scopes = ['profile:read', 'catalog:read', 'schedule:read'];
      late StateSetter update;
      session.http.access = 'test';
      await tester.runAsync(session.recheck);
      expect(session.member, isTrue);
      await mount(
        tester,
        session,
        'grants',
        view: (c) {
          final list =
              routes['grants']!.view(c) as Load<List<AuthorizedGrant>?>;
          return StatefulBuilder(
            builder: (_, set) {
              update = set;
              return list.display([
                AuthorizedGrant.fromJson(grant(scopes)),
              ], () {});
            },
          );
        },
      );
      final button = find.widgetWithText(
        TextButton,
        label('openPlatform.authorizedApps.partial'),
      );
      await tap(tester, find.text('profile:read'));
      await tap(tester, find.text('catalog:read'));
      await tap(tester, button);
      await tap(tester, find.text(label('common.confirm')));
      expect(calls.single.queryParameters, {
        'grant_id': id,
        'scopes': 'profile:read,catalog:read',
      });
      expect(tester.widget<TextButton>(button).onPressed, isNull);
      await tap(tester, find.text('profile:read'));
      update(() => scopes.removeAt(0));
      await tester.pumpAndSettle();
      expect(tester.widget<TextButton>(button).onPressed, isNull);
      await tap(tester, find.text('catalog:read'));
      expect(tester.widget<TextButton>(button).onPressed, isNotNull);
    },
  );

  for (final pending in [false, true]) {
    testWidgets(
      'published resource with a restricted ${pending ? "pending" : "draft"} version',
      (tester) async {
        Object? edited;
        final session = controller(
          Transport((o) {
            if (o.path.endsWith('/resources/meta')) {
              return response({
                'categories': <Object>[],
                'max_bytes': 1024,
                'max_files': 3,
                'upload_enabled': true,
              });
            }
            if (o.path.endsWith('/courses')) {
              return response({
                'items': <Object>[],
                'next_cursor': '',
                'total': 0,
                'facets': {
                  'campuses': <Object>[],
                  'departments': <Object>[],
                  'categories': <Object>[],
                  'natures': <Object>[],
                },
              });
            }
            if (o.method == 'PUT' || o.method == 'POST') {
              if (o.method == 'PUT') {
                edited = o.data is String
                    ? jsonDecode(o.data as String)
                    : o.data;
              }
              return response({
                'id': id,
                'revision': 3,
                'short_code': 'R1',
                'state': 'pending',
              });
            }
            expect(o.path, '/api/v1/me/resources');
            expect(o.uri.queryParameters['short_code'], 'R1');
            return response({
              'items': [
                {
                  'id': id,
                  'short_code': 'R1',
                  'school': 'east',
                  'campus': 'main',
                  'course_id': 'course',
                  'course_name': 'Math',
                  'uploader': null,
                  'mine': true,
                  'state': 'published',
                  'access': 'public',
                  'revision': 2,
                  'version': {
                    'id': 'version',
                    'version_no': 2,
                    'state': pending ? 'pending' : 'draft',
                    'title': 'Notes',
                    'origin_kind': 'unknown',
                    'category_id': 'category',
                    'access': 'restricted',
                    'files': [
                      {
                        'id': 'file',
                        'media_asset_id': 'asset',
                        'display_name': 'notes.bin',
                        'mime_type': 'application/octet-stream',
                        'sha256': 'digest',
                        'size_bytes': 1,
                      },
                    ],
                  },
                },
              ],
            });
          }),
        );
        await mount(
          tester,
          session,
          'resource',
          query: 'school=east&mine=1&code=R1',
          destinations: {'upload': routes['upload']!.view},
        );
        expect(find.text('Notes'), findsOneWidget);
        final edit = find.text(label('resources.edit'));
        if (pending) {
          expect(edit, findsNothing);
          return;
        }
        await tap(tester, edit);
        await tap(tester, find.text(label('common.submit')));
        expect(edited, containsPair('access', 'restricted'));
        expect(edited, containsPair('expected_revision', 2));
      },
    );
  }

  testWidgets('a folded review hides its body and follow-ups until expanded', (
    tester,
  ) async {
    final s = controller(Transport((_) => throw StateError('Unexpected HTTP')));
    final review = Review.fromJson({
      'id': id,
      'short_code': 'R1',
      'kind': 'course',
      'school': 'east',
      'school_id': 'school',
      'campus': 'main',
      'state': 'published',
      'signed': false,
      'is_anonymous': true,
      'is_root_author': true,
      'anonymous_seq': 0,
      'revision': 1,
      'can_teacher_reply': false,
      'can_republish': false,
      'can_appeal': false,
      'created_at': stamp,
      'updated_at': stamp,
      'teacher_reply': false,
      'disclosures': [],
      'downvotes': 10,
      'enrollment_verified': false,
      'featured': false,
      'folded': true,
      'low_score_fold_threshold': -5,
      'mine': false,
      'moderation_reason_code': '',
      'my_vote': 0,
      'reply_count': 0,
      'show_teacher_badge': false,
      'target_id': id,
      'target_kind': 'course',
      'target_name': 'Math',
      'target_short_code': 'C1',
      'teacher_ids': [],
      'teacher_names': [],
      'term_name': '',
      'title': 'Review',
      'upvotes': 0,
      'body': 'Folded body',
      'appends': [
        {
          'id': 'append',
          'state': 'published',
          'body': 'Extra text',
          'created_at': stamp,
        },
      ],
    });
    await mount(
      tester,
      s,
      'test',
      view: (c) => reviewTile(c, review, () {}, detail: true),
    );
    expect(
      find.textContaining(label('academic.review.lowScoreWarning')),
      findsOneWidget,
    );
    expect(find.textContaining('Folded body'), findsNothing);
    expect(find.textContaining('Extra text'), findsNothing);
    await tap(tester, find.text(label('academic.review.expand')));
    expect(find.textContaining('Folded body'), findsOneWidget);
    expect(find.textContaining('Extra text'), findsOneWidget);
    await tap(tester, find.text(label('academic.review.collapse')));
    expect(find.textContaining('Folded body'), findsNothing);
  });

  testWidgets(
    'recent course links to compare and clear requires confirmation',
    (tester) async {
      var cleared = false;
      final session = controller(
        Transport((o) {
          if (o.path.endsWith('/session')) return response(principal());
          expect(o.path, '/api/v1/me/recent-courses');
          if (o.method == 'DELETE') {
            cleared = true;
            return response(null, status: 204);
          }
          return response([
            if (!cleared)
              {
                'course_code': 'C1',
                'course_id': id,
                'credits': 2,
                'department': 'D',
                'english_name': 'Example',
                'name': 'Example',
                'school': 'west',
                'short_code': 'A1',
                'visited_at': stamp,
              },
          ]);
        }),
      );
      await signIn(tester, session, 'reviews');
      session.capabilities = ['catalog', 'reviews'];
      await mount(tester, session, 'recentCourses');
      await tap(tester, find.text(label('compare.add')));
      expect(find.text(id), findsOneWidget);
      GoRouter.of(tester.element(find.text(id))).pop();
      await tester.pumpAndSettle();
      await tap(tester, find.text(label('compare.clearRecent')));
      expect(cleared, isFalse);
      await tap(tester, find.text(label('common.confirm')));
      expect(cleared, isTrue);
      expect(find.text(label('common.empty')), findsOneWidget);
    },
  );

  for (final editable in [true, false]) {
    testWidgets(
      'teacher notes use course-specific edit permission ($editable)',
      (tester) async {
        Object? submitted;
        final session = controller(
          Transport((o) {
            if (o.path == '/api/v1/auth/session') return response(principal());
            expect(o.path, '/api/v1/schools/east/courses/C1/teacher-notes');
            if (o.method == 'PUT') {
              submitted = o.data is String
                  ? jsonDecode(o.data as String)
                  : o.data;
              return response({
                'id': id,
                'mine': true,
                'created_at': stamp,
                'updated_at': stamp,
                'revision': 1,
                'assessment': 'Presentation',
                'references_text': '',
                'office_hours': '',
                'teacher_id': 'teacher',
                'teacher_name': 'Test',
                'teacher_short_code': 'T1',
              });
            }
            return response({
              'can_edit': editable,
              if (editable) 'editable_teacher_id': 'teacher',
              'items': <Object>[],
            });
          }),
        );
        session.http.access = 'test';
        await tester.runAsync(session.recheck);
        expect(session.member, isTrue);
        await mount(
          tester,
          session,
          'test',
          view: (c) => teacherNotes(c, 'east', 'C1'),
        );
        final edit = find.text(label('academic.teacherNotes.edit'));
        expect(edit, editable ? findsOneWidget : findsNothing);
        if (!editable) return;
        await tap(tester, edit);
        await tester.enterText(
          find.byType(TextFormField).first,
          'Presentation',
        );
        await tap(tester, find.text(label('common.save')));
        expect(submitted, {
          'assessment': 'Presentation',
          'references_text': '',
          'office_hours': '',
        });
      },
    );
  }

  testWidgets('review vote history follows the server cursor', (tester) async {
    final session = controller(
      Transport((o) {
        expect(o.path, '/api/v1/me/review-votes');
        final second = o.uri.queryParameters['cursor'] == 'second';
        return response({
          'items': [
            {
              'review_id': id,
              'short_code': second ? 'R2' : 'R1',
              'vote': second ? -1 : 1,
            },
          ],
          if (!second) 'next_cursor': 'second',
        });
      }),
    );
    await mount(tester, session, 'reviewVotes');
    expect(find.text('R1'), findsOneWidget);
    expect(find.text('R2'), findsOneWidget);
    expect(find.text(label('common.loadMore')), findsNothing);
  });

  test('ticket reply lock, assessment and report vocabularies', () {
    expect(canReplyToTicket(MemberFeedbackDetailState.spam), isFalse);
    expect(canReplyToTicket(MemberFeedbackDetailState.resolved), isFalse);
    expect(canReplyToTicket(MemberFeedbackDetailState.processing), isTrue);
    expect(NewReviewAssessmentMethod.values, hasLength(5));
    expect(ViolationCategory.values, hasLength(24));
  });

  test('attachment reader requires a global grant and a stored file', () {
    FeedbackAttachment file(FeedbackAttachmentStatus status) =>
        FeedbackAttachment(
          createdAt: DateTime.utc(2026),
          filename: 'demo.txt',
          id: id,
          messageId: id,
          mimeType: 'text/plain',
          sizeBytes: 5,
          status: status,
        );
    final stored = file(FeedbackAttachmentStatus.stored);
    expect(canDownloadAttachment(principal(), stored), isFalse);
    expect(
      canDownloadAttachment(
        principal(
          grants: const [Grant(permission: 'feedback.read', school: 'east')],
        ),
        stored,
      ),
      isFalse,
    );
    final reader = principal(
      grants: const [Grant(permission: 'feedback.read')],
    );
    expect(canDownloadAttachment(reader, stored), isTrue);
    expect(
      canDownloadAttachment(reader, file(FeedbackAttachmentStatus.rejected)),
      isFalse,
    );
  });

  test('ZIP limits include exactly 50 files and exactly 2 GiB', () {
    ResourceFile file(int bytes) => ResourceFile(
      displayName: 'test',
      id: id,
      mimeType: 'text/plain',
      sha256: '',
      sizeBytes: bytes,
    );
    expect(fitsPackage(List.filled(50, file(1))), isTrue);
    expect(fitsPackage(List.filled(51, file(1))), isFalse);
    expect(fitsPackage([file(1 << 30), file(1 << 30)]), isTrue);
    expect(fitsPackage([file(1 << 30), file((1 << 30) + 1)]), isFalse);
  });

  test('single file redirect does not forward authorization or application headers', () async {
    final s = controller(
      Transport((o) {
        if (o.uri.host == 'localhost') {
          expect(o.headers['Authorization'], 'Bearer demo');
          return ResponseBody.fromString(
            '',
            307,
            headers: {
              'x-stuhelper-delivery-purpose': ['explicit_export'],
              'location': ['https://storage.example/doc?signature=sample'],
            },
          );
        }
        expect(o.uri.host, 'storage.example');
        expect(
          o.headers.keys.map((k) => k.toLowerCase()),
          isNot(contains('authorization')),
        );
        expect(
          o.headers.keys.map((k) => k.toLowerCase()),
          isNot(contains('accept-language')),
        );
        expect(o.followRedirects, isFalse);
        return ResponseBody.fromString('hello', 200);
      }),
    );
    s.http.access = 'demo';
    final files = _Documents();
    await s.http.download(
      '/api/v1/resources/code/files/$id/download?ticket=sample',
      'text/plain',
      files,
      userAction: UserExport(),
    );
    expect(utf8.decode(files.data), 'hello');
  });
}
