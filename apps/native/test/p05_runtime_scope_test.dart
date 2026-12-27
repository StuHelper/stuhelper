import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'fixture.dart';
import 'mobile_fixture.dart';
import 'transport.dart';

SessionController _session(
  Transport adapter, {
  StuHelperNativeExtension? extension,
  MemorySchools? store,
}) {
  final container = ProviderContainer(
    overrides: [
      extensionsProvider.overrideWithValue([?extension]),
      sessionProvider.overrideWith(
        () => SessionController(
          adapter: adapter,
          schoolStore: store ?? MemorySchools(),
          vault: MemoryVault(),
          receiver: TestBrowser(),
          browser: TestBrowser(),
        ),
      ),
    ],
  );
  addTearDown(container.dispose);
  return container.read(sessionProvider.notifier);
}

Future<void> _forbidden(Future<Object?> request) => expectLater(
  request,
  throwsA(isA<DioException>().having(statusOf, 'status', 403)),
);

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test(
    '403 clears before any JSON bytes with an installed challenge handler',
    () async {
      final headers = Completer<void>();
      final body = StreamController<Uint8List>(onListen: headers.complete);
      var ended = 0;
      final s = _session(
        Transport((r) {
          if (r.path.endsWith('/session')) return response(principal());
          if (r.path.endsWith('/schools')) return response([], tag: '"cache"');
          return ResponseBody(
            body.stream,
            403,
            headers: {
              'content-type': ['application/json'],
              'x-eligibility-missing': ['step'],
            },
          );
        }),
        extension: StuHelperNativeExtension(
          id: 'sample',
          onSessionCleared: () => ended++,
          onChallenge: (_, _) async => fail('ordinary rejection'),
        ),
      );
      s.http.access = 'test';
      await s.recheck();
      await s.api.listSchools();
      expect(s.http.cacheSize, 1);
      final before = s.sensitive.value;
      s.unreadCount.value = 8;
      final request = expectLater(
        s.api.searchCatalog(q: 'denied'),
        throwsA(
          isA<DioException>()
              .having(problemKey, 'code', 'error.eligibility_required')
              .having((e) => problemMeta(e)?.eligibilityMissing, 'missing', [
                'step',
              ]),
        ),
      );
      await headers.future;
      try {
        expect(s.http.cacheSize, 0);
        expect(s.unreadCount.value, isNull);
        expect(s.sensitive.value, greaterThan(before));
        expect(ended, 0);
      } finally {
        body.add(utf8.encode('{"code":"eligibility_required"}'));
        await body.close();
        await request;
      }
      expect(ended, 0);
    },
  );

  test(
    'four concurrent denials share confirmation and recover unread once',
    () async {
      final f = MobileFixture();
      final confirming = Completer<void>();
      final release = Completer<void>();
      final first = Completer<void>(), recovered = Completer<void>();
      var checks = 0, reads = 0, denied = 0;
      final s = controller(
        Transport((r) async {
          if (r.path.endsWith('/session') && ++checks == 2) {
            confirming.complete();
            await release.future;
          }
          if (r.path.endsWith('/unread-count')) {
            reads++;
          } else if (!r.path.endsWith('/session')) {
            denied++;
            return response({}, status: 403);
          }
          return f.handle(r);
        }),
      );
      s.http.access = 'test';
      s.capabilities = ['notifications'];
      s.unreadCount.addListener(() {
        if (s.unreadCount.value == 3) first.complete();
        if (s.unreadCount.value == 11) recovered.complete();
      });
      await s.recheck();
      final events = <int>[];
      s.reconfirmed.addListener(
        () => events.add(s.reconfirmed.value!.sessionEpoch),
      );
      await first.future;
      expect(s.unreadCount.value, 3);
      final requests = Future.wait([
        for (var i = 0; i < 4; i++) _forbidden(s.api.searchCatalog(q: 'q$i')),
      ]);
      await confirming.future;
      await Future<void>.delayed(Duration.zero);
      expect(s.unreadCount.value, isNull);
      f.unread = 11;
      release.complete();
      await requests;
      await recovered.future;
      expect(events, [s.sessionEpoch]);
      expect(s.unreadCount.value, 11);
      expect((checks, reads, denied), (2, 2, 4));
    },
  );

  for (final (candidates, expected) in [
    (<String>[], ''),
    (['invalid', 'west', 'west'], 'west'),
    (['west', 'east'], ''),
  ]) {
    test(
      'automatic choice requires one active suggestion: $candidates',
      () async {
        final f = MobileFixture();
        final s = _session(
          Transport(f.handle),
          extension: StuHelperNativeExtension(
            id: 'sample',
            resolveDefaultSchool: (_) async => candidates,
          ),
        );
        s.http.access = 'test';
        await s.recheck();
        await s.loadSchools();
        expect(s.http.school, expected);
        expect(f.calls.where((r) => r.method != 'GET'), isEmpty);
      },
    );
  }

  test('manual choice wins a delayed suggestion', () async {
    final f = MobileFixture();
    final started = Completer<void>(), result = Completer<List<String>>();
    final s = _session(
      Transport(f.handle),
      extension: StuHelperNativeExtension(
        id: 'sample',
        resolveDefaultSchool: (_) {
          started.complete();
          return result.future;
        },
      ),
    );
    s.http.access = 'test';
    await s.recheck();
    final load = s.loadSchools();
    await started.future;
    final choice = s.chooseSchool('east');
    result.complete(['west']);
    await Future.wait([load, choice]);
    expect(s.http.school, 'east');
    expect(s.schoolEpoch, 1);
    expect(f.calls.where((r) => r.method != 'GET'), isEmpty);
  });

  testWidgets(
    'settings survives a switch and never passes an old school to actions',
    (t) async {
      final f = MobileFixture();
      await f.mount(t);
      final router = f.router(t);
      router.go('/me/settings?school=east&tab=language');
      await t.pumpAndSettle();
      expect(router.state.uri.toString(), '/me/settings?tab=language');
      final c = t.element(find.byType(ShPageScaffold));
      expect(c.route('notifications', {'school': 'west'}), '/notifications');
      expect(
        c.route('subject', {'code': '1234567890'}),
        '/me/subject?code=1234567890',
      );
      expect(
        Uri.parse(c.route('review', {'school': 'west'}))
            .queryParameters['school'],
        'west',
      );
      await tapKey(t, 'tab-campus');
      await f.session.chooseSchool('west');
      await t.pumpAndSettle();
      await tapKey(t, 'tab-me');
      expect(router.state.uri.toString(), '/me/settings?tab=language');
      expect(c.mounted, isTrue);
      expect(
        c.route('schedule', {'school': 'east'}),
        '/me/schedule?school=west',
      );
      expect(f.session.unreadCount.value, 3);
    },
  );

  testWidgets(
    'switch disposes retained and parent forms without rebuilding either',
    (t) async {
      final f = MobileFixture();
      final disposed = <String>[];
      final builds = <String>[];
      final ext = StuHelperNativeExtension(
        id: 'sample',
        routes: {
          for (final name in ['listSample', 'editSample'])
            name: AppRouteMeta(
              titleKey: 'common.edit',
              school: true,
              sensitive: name == 'editSample',
              view: (c) {
                builds.add('$name-${c.school}');
                return _Form(onDispose: () => disposed.add(name));
              },
            ),
        },
      );
      await f.mount(t, extensions: [ext]);
      final router = f.router(t);
      router.go('/me/listSample?school=east');
      await t.pumpAndSettle();
      await tapKey(t, 'tab-campus');
      unawaited(router.push<void>('/editSample?school=east'));
      await t.pumpAndSettle();
      final oldBuilds = builds.length;
      await f.session.chooseSchool('west');
      await t.pumpAndSettle();
      await tapKey(t, 'tab-me');
      expect(router.state.uri.path, '/me');
      expect(disposed, containsAll(['listSample', 'editSample']));
      expect(builds.length, oldBuilds);
    },
  );

  test('unknown and account intents cannot inherit the previous school', () {
    final s = controller(Transport((_) => fail('unexpected network request')));
    s.http.changeSchool('east');
    for (final name in ['notifications', 'settings', 'me']) {
      s.remember(name, {'school': 'west', 'tab': 'recent'}, scoped: true);
      expect(s.pendingIntent!.school, isEmpty);
      expect(s.pendingIntent!.params, {'tab': 'recent'});
    }
    s.remember('subject', {'code': '1234567890'}, scoped: true);
    expect(s.pendingIntent!.school, isEmpty);
    expect(routes['wiki']!.queryFor(s, {})['school'], 'east');
    expect(routes['wiki']!.queryFor(s, {'school': 'west'})['school'], 'west');
    s.remember('wikiPage', {'code': '1234567890'}, scoped: true);
    expect(s.pendingIntent!.school, isEmpty);
    s.remember('wikiPage', {
      'school': 'west',
      'code': '1234567890',
      'anchor': 'section2',
    }, scoped: true);
    expect(s.pendingIntent!.school, 'west');
    expect(s.pendingIntent!.params, {
      'code': '1234567890',
      'anchor': 'section2',
    });
    s.remember('editor', {'school': 'west', 'draft': 'a1'}, scoped: true);
    expect(s.pendingIntent!.school, 'west');
    expect(
      routes.entries.where((e) => e.value.protectedContent).map((e) => e.key),
      unorderedEquals(['subject', 'resource', 'review', 'wiki', 'wikiPage']),
    );
  });

  testWidgets('subject defaults follow the course and teacher kinds', (
    t,
  ) async {
    final f = MobileFixture();
    await f.mount(
      t,
      extensions: const [
        StuHelperNativeExtension(
          id: 'titles',
          i18nBundles: {
            'en-US': {
              'academic.subject.courseTitle': 'Course details',
              'academic.subject.teacherTitle': 'Teacher details',
            },
          },
        ),
      ],
    );
    final router = f.router(t);
    for (final (kind, key) in [
      ('course', 'academic.subject.courseTitle'),
      ('teacher', 'academic.subject.teacherTitle'),
    ]) {
      router.go('/subject?kind=$kind&code=1234567890&school=east');
      await t.pumpAndSettle();
      final bar = find.byType(SliverAppBar);
      expect(
        find.descendant(of: bar, matching: find.text(t.element(bar).tr(key))),
        findsOneWidget,
      );
    }
  });

  testWidgets('a title belongs only to the visible successful page body', (
    t,
  ) async {
    final f = MobileFixture();
    final name = ValueNotifier('Example detail A');
    addTearDown(name.dispose);
    var failed = false;
    late VoidCallback reload;
    final ext = StuHelperNativeExtension(
      id: 'titles',
      routes: {
        'detail': AppRouteMeta(
          titleKey: 'common.edit',
          sliver: true,
          protectedContent: true,
          view: (_) => Load.sliver(
            () async {
              if (failed) throw const FormatException();
              return 'content';
            },
            (value, refresh) {
              reload = refresh;
              return ValueListenableBuilder(
                valueListenable: name,
                builder: (_, title, _) =>
                    ShPageTitle(title: title, child: box(Text(value))),
              );
            },
          ),
        ),
      },
    );
    await f.mount(t, extensions: [ext]);
    final router = f.router(t);
    router.go('/me/detail');
    await t.pumpAndSettle();
    final bar = find.byType(SliverAppBar);
    final fallback = t.element(bar).tr('common.edit');
    void expectTitle(String title) {
      expect(
        find.descendant(of: bar, matching: find.text(title)),
        findsOneWidget,
      );
    }

    expectTitle(name.value);
    name.value = 'Example detail B';
    await t.pumpAndSettle();
    expectTitle(name.value);
    await tapKey(t, 'tab-campus');
    expect(find.text(name.value, skipOffstage: false), findsNothing);
    await tapKey(t, 'tab-me');
    expectTitle(name.value);
    failed = true;
    reload();
    await t.pumpAndSettle();
    expect(find.byType(ShErrorCard), findsOneWidget);
    expectTitle(fallback);
    failed = false;
    reload();
    await t.pumpAndSettle();
    expectTitle(name.value);
    f.session.http.invalidateAuthorization();
    await t.pumpAndSettle();
    expectTitle(fallback);
    expect(find.text(name.value), findsNothing);
    router.go('/me/settings');
    await t.pumpAndSettle();
    expectTitle(t.element(bar).tr('nav.settings'));
  });

  testWidgets(
    'successful boxes and slivers are protected without covering global chrome or errors',
    (t) async {
      final f = MobileFixture();
      var failed = false;
      final ext = StuHelperNativeExtension(
        id: 'sample',
        overlayBuilder: (_, child) =>
            KeyedSubtree(key: const ValueKey('global'), child: child),
        protectedContentBuilder: (_, child, {required sliver}) =>
            KeyedSubtree(key: ValueKey('protected-$sliver'), child: child),
        routes: {
          for (final sliver in [false, true])
            'detail$sliver': AppRouteMeta(
              titleKey: 'common.edit',
              protectedContent: true,
              sliver: sliver,
              view: (c) {
                Future<String> read() async {
                  if (failed) throw const FormatException();
                  return 'body';
                }

                return sliver
                    ? Load.sliver(read, (v, _) => box(Text(v)))
                    : Load(read, (v, _) => Text(v));
              },
            ),
        },
      );
      await f.mount(t, extensions: [ext]);
      final router = f.router(t);
      for (final sliver in [true, false]) {
        router.go('/me/detail$sliver');
        await t.pumpAndSettle();
        final local = find.byKey(ValueKey('protected-$sliver'));
        expect(
          find.descendant(of: local, matching: find.text('body')),
          findsOneWidget,
        );
        expect(
          find.descendant(of: local, matching: find.byType(SliverAppBar)),
          findsNothing,
        );
        await tapKey(t, 'tab-campus');
        expect(
          find.byKey(ValueKey('protected-$sliver'), skipOffstage: false),
          findsNothing,
        );
        await tapKey(t, 'tab-me');
        f.session.http.invalidateAuthorization();
        await t.pumpAndSettle();
        expect(local, findsNothing);
        expect(find.text('body'), findsNothing);
        failed = true;
        await t.tap(find.text('Retry'));
        await t.pumpAndSettle();
        expect(find.byType(ShErrorCard), findsOneWidget);
        expect(local, findsNothing);
        expect(find.byKey(const ValueKey('global')), findsOneWidget);
        failed = false;
      }
    },
  );

  testWidgets('a stale action awaiting input never sends an old-school write', (
    t,
  ) async {
    final f = MobileFixture();
    final release = Completer<void>();
    final ext = StuHelperNativeExtension(
      id: 'sample',
      routes: {
        'form': AppRouteMeta(
          school: true,
          sensitive: true,
          titleKey: 'common.edit',
          view: (c) {
            final s = c.session, school = c.school;
            return Run('save', () async {
              await release.future;
              await s.http.createApiClient(
                (d) => d.post<Object?>('/api/v1/schools/$school/sample'),
              );
            });
          },
        ),
      },
    );
    await f.mount(t, extensions: [ext]);
    final router = f.router(t);
    router.go('/me/settings');
    await t.pumpAndSettle();
    unawaited(router.push<void>('/form?school=east'));
    await t.pumpAndSettle();
    await t.tap(find.text('save'));
    await t.pump();
    await f.session.chooseSchool('west');
    await t.pumpAndSettle();
    release.complete();
    await t.pumpAndSettle();
    expect(router.state.uri.path, '/me/settings');
    expect(f.calls.where((r) => r.path.endsWith('/sample')), isEmpty);
  });

  test('a failed verification ends the session without replacing the original refusal', () async {
    var checks = 0, ended = 0;
    final s = _session(
      Transport((r) {
        if (r.path.endsWith('/session')) {
          if (++checks == 1) return response(principal());
          return response({}, status: 503);
        }
        return response({'code': 'eligibility_required'}, status: 403);
      }),
      extension: StuHelperNativeExtension(
        id: 'sample',
        onSessionCleared: () => ended++,
      ),
    );
    s.http.access = 'a';
    await s.recheck();
    await _forbidden(s.api.searchCatalog(q: 'value'));
    expect(s.user, isNull);
    expect(s.http.access, isNull);
    expect(ended, 1);
    expect(s.reconfirmed.value, isNull);
  });

  test('rejected unread recovery and directly denied waiting never restart one another', () async {
    var checks = 0, reads = 0;
    final finished = Completer<void>();
    final s = controller(
      Transport((r) {
        if (r.path.endsWith('/session')) {
          if (++checks == 3) finished.complete();
          return response(principal(admin: true));
        }
        if (r.path.endsWith('/unread-count')) reads++;
        return response({}, status: 403);
      }),
    );
    s.http.access = 'a';
    await s.recheck();
    s.capabilities = ['moderation', 'notifications'];
    var events = 0;
    s.reconfirmed.addListener(() {
      events++;
      expect(s.takeWaitingRecovery(), isFalse);
    });
    await _forbidden(s.api.moderationSummary());
    await finished.future;
    await s.recheck();
    expect((checks, reads, events), (3, 1, 1));
    expect(s.unreadCount.value, isNull);
    expect(s.unreadError.value, 'error.forbidden');
  });

  for (final outcome in [
    'background',
    'newAccount',
    'newReceipt',
    'credentials',
    'revoked',
    'success',
  ]) {
    test('confirmation respects $outcome', () async {
      final gate = Completer<void>(), entered = Completer<void>();
      var checks = 0, reads = 0, ended = 0;
      final s = _session(
        Transport((r) async {
          if (r.path.endsWith('/session')) {
            if (++checks == 1) return response(principal(admin: true));
            entered.complete();
            await gate.future;
            return response(
              principal(
                id: outcome == 'newAccount' ? 'other' : 'one',
                admin: outcome != 'revoked',
              ),
            );
          }
          if (r.path.endsWith('/unread-count')) {
            reads++;
            return response(MobileFixture().count);
          }
          return response({}, status: 403);
        }),
        extension: StuHelperNativeExtension(
          id: 'sample',
          onSessionCleared: () => ended++,
        ),
      );
      s.http.access = 'a';
      await s.recheck();
      s.capabilities = ['notifications', 'moderation'];
      final pending = _forbidden(s.api.searchCatalog(q: 'denied'));
      await entered.future;
      if (outcome == 'background') {
        s.didChangeAppLifecycleState(AppLifecycleState.paused);
      }
      if (outcome == 'credentials') s.http.access = 'other';
      if (outcome == 'newReceipt') {
        final f = MobileFixture()..unread = 1;
        await s.acknowledge(Future.value(UnreadSummary.fromJson(f.count)));
      }
      gate.complete();
      await pending;
      await Future<void>.delayed(Duration.zero);
      if (outcome == 'newReceipt') {
        expect(s.unreadCount.value, 1);
        expect(reads, 0);
      } else if (outcome == 'revoked') {
        expect(s.takeWaitingRecovery(), isFalse);
        expect(ended, 0);
      } else if (outcome == 'success') {
        expect(s.takeWaitingRecovery(), isTrue);
        expect(s.takeWaitingRecovery(), isFalse);
      } else {
        expect(ended, outcome == 'background' ? 0 : 1);
        expect(s.reconfirmed.value, isNull);
        expect(s.unreadCount.value, isNull);
        expect(reads, 0);
      }
    });
  }

  testWidgets(
    'an explicit resource survives login while an account deep link drops school',
    (t) async {
      for (final (destination, expected) in [
        ('/detail?school=west&id=x', '/detail?id=x&school=west'),
        ('/profileSample?school=west&tab=recent', '/profileSample?tab=recent'),
      ]) {
        final f = MobileFixture(guest: true);
        f.store.values['one'] = 'east';
        final ext = StuHelperNativeExtension(
          id: 'sample',
          routes: {
            'detail': AppRouteMeta(
              titleKey: 'common.edit',
              school: true,
              schoolSource: RouteSchoolSource.resource,
              view: (c) => Text('school=${c.school}'),
            ),
            'profileSample': AppRouteMeta(
              titleKey: 'common.edit',
              view: (c) => Text('school=${c.school}'),
            ),
          },
        );
        await f.mount(t, extensions: [ext]);
        final router = f.router(t);
        router.go(destination);
        await t.pumpAndSettle();
        expect(router.state.uri.path, '/auth');
        final login = f.session.local('demo', 'test');
        await t.pumpAndSettle();
        await login;
        expect(router.state.uri.toString(), expected);
        expect(f.session.pendingIntent, isNull);
        expect(
          find.text(
            destination.startsWith('/detail') ? 'school=west' : 'school=',
          ),
          findsOneWidget,
        );
        expect(
          f.session.http.school,
          destination.startsWith('/detail') ? 'west' : 'east',
        );
        expect(f.calls.where((r) => r.method == 'PATCH'), isEmpty);
        await t.pumpWidget(const SizedBox.shrink());
      }
    },
  );

  testWidgets('an active scoped child returns to the original settings page', (
    t,
  ) async {
    final f = MobileFixture();
    await f.mount(t);
    final router = f.router(t);
    router.go('/me/settings');
    await t.pumpAndSettle();
    final original = t.element(find.byType(ShPageScaffold));
    original.visit('schedule');
    await t.pumpAndSettle();
    expect(router.state.uri.toString(), '/me/schedule?school=east');
    final n = f.calls.length;
    await f.session.chooseSchool('west');
    await t.pumpAndSettle();
    expect(original.mounted, isTrue);
    expect(router.state.uri.path, '/me/settings');
    expect(
      f.calls.skip(n).where((r) => r.uri.toString().contains('east')),
      isEmpty,
    );
    original.visit('schedule');
    await t.pumpAndSettle();
    expect(router.state.uri.toString(), '/me/schedule?school=west');
    expect(
      f.calls
          .lastWhere((r) => r.path.endsWith('/next-class-day'))
          .uri
          .queryParameters['school'],
      'west',
    );
  });

  test(
    'explicit, local, preferred and sole active schools precede suggestions',
    () async {
      for (final priority in ['explicit', 'local', 'preferred', 'sole']) {
        final f = MobileFixture()
          ..preferred = priority == 'sole' ? 'inactive' : 'west';
        if (priority == 'explicit' || priority == 'local') {
          f.store.values['one'] = 'east';
        }
        var suggestions = 0;
        final s = _session(
          Transport((r) {
            if (priority == 'sole' && r.path.endsWith('/schools')) {
              return response([
                testSchool('west'),
                {...testSchool('inactive'), 'status': 'disabled'},
              ]);
            }
            return f.handle(r);
          }),
          store: f.store,
          extension: StuHelperNativeExtension(
            id: 'sample',
            resolveDefaultSchool: (_) async {
              suggestions++;
              return ['east'];
            },
          ),
        );
        s.http.access = 'test';
        await s.recheck();
        if (priority == 'explicit') {
          s.remember('subject', {'school': 'west'}, scoped: true);
        }
        await s.loadSchools();
        expect(
          s.http.school,
          priority == 'local' ? 'east' : 'west',
          reason: priority,
        );
        expect(suggestions, 0);
        expect(f.calls.where((r) => r.method != 'GET'), isEmpty);
      }
    },
  );

  test(
    'a repeated challenge is terminal before its delayed body, exactly once',
    () async {
      final header = Completer<void>();
      final body = StreamController<Uint8List>(onListen: header.complete);
      var attempts = 0, challenges = 0;
      final s = _session(
        Transport((r) {
          if (r.path.endsWith('/session')) return response(principal());
          if (r.path.endsWith('/schools')) return response([], tag: '"cached"');
          return ResponseBody(
            ++attempts == 1 ? Stream.value(utf8.encode('{}')) : body.stream,
            403,
            headers: {
              'content-type': ['application/json'],
              'X-Guard-Challenge': ['required; mode=member'],
            },
          );
        }),
        extension: StuHelperNativeExtension(
          id: 'sample',
          onChallenge: (_, _) async {
            challenges++;
            return true;
          },
        ),
      );
      s.http.access = 'test';
      await s.recheck();
      await s.api.listSchools();
      final pending = _forbidden(s.api.searchCatalog(q: 'blocked'));
      await header.future;
      expect(s.http.cacheSize, 0);
      expect(s.denialEpoch, 1);
      body.add(utf8.encode('{}'));
      await body.close();
      await pending;
      expect((attempts, challenges, s.denialEpoch), (2, 1, 1));
    },
  );

  test(
    'a rejected response keeps its status and headers if the JSON is malformed',
    () async {
      final s = controller(
        Transport((r) {
          if (r.path.endsWith('/session')) return response(principal());
          return ResponseBody.fromString(
            '{',
            403,
            headers: {
              'content-type': ['application/json'],
              'x-eligibility-missing': ['step'],
            },
          );
        }),
      );
      s.http.access = 'test';
      await s.recheck();
      await expectLater(
        s.api.searchCatalog(q: 'broken'),
        throwsA(
          isA<DioException>().having(statusOf, 'status', 403).having(
            (e) => problemMeta(e)?.eligibilityMissing,
            'missing',
            ['step'],
          ),
        ),
      );
      expect(s.denialEpoch, 1);
      expect(s.user?.id, 'one');
    },
  );

  test(
    'school operations cannot cross a session boundary while awaiting input',
    () async {
      final requests = <String>[];
      final s = controller(
        Transport((r) {
          requests.add(r.path);
          return response([]);
        }),
      );
      final release = Completer<void>();
      final pending = s.http.inSchool(s.schoolEpoch, () async {
        await release.future;
        await s.http.createApiClient(
          (d) => d.post<Object?>('/api/v1/me/review-drafts'),
        );
      });
      final failure = expectLater(pending, throwsStateError);
      await s.logout();
      release.complete();
      await failure;
      expect(requests, isEmpty);
    },
  );

  test('failed token rotation ends the session and does not replay the original write', () async {
    var ended = 0, writes = 0, refreshes = 0;
    final s = _session(
      Transport((r) {
        if (r.path.endsWith('/session')) return response(principal());
        if (r.path.endsWith('/tokens')) return response(tokens('initial'));
        if (r.path.endsWith('/refresh')) {
          refreshes++;
          return response({}, status: 503);
        }
        writes++;
        return response({}, status: 401);
      }),
      extension: StuHelperNativeExtension(
        id: 'sample',
        onSessionCleared: () => ended++,
      ),
    );
    await s.local('demo', 'test');
    await expectLater(
      s.http.createApiClient((d) => d.post<Object?>('/api/v1/sample')),
      throwsA(isA<DioException>().having(statusOf, 'status', 401)),
    );
    expect((ended, writes, refreshes), (1, 1, 1));
    expect(s.user, isNull);
    expect(s.http.access, isNull);
  });

  test('switch cancels requests at the adapter', () async {
    final started = Completer<RequestOptions>(),
        finish = Completer<ResponseBody>();
    final s = controller(
      Transport((r) {
        started.complete(r);
        return finish.future;
      }),
    );
    s.http.changeSchool('east');
    final pending = expectLater(
      s.api.listSchoolCourses(school: 'east'),
      throwsStateError,
    );
    final old = await started.future;
    s.http.changeSchool('west');
    finish.complete(response({'items': <Object>[]}));
    await pending;
    expect(old.cancelToken!.isCancelled, isTrue);
  });
}

class _Form extends StatefulWidget {
  const _Form({required this.onDispose});
  final VoidCallback onDispose;
  @override
  State<_Form> createState() => _FormState();
}

class _FormState extends State<_Form> {
  final input = TextEditingController();
  @override
  Widget build(BuildContext context) => TextField(controller: input);
  @override
  void dispose() {
    input.dispose();
    widget.onDispose();
    super.dispose();
  }
}
