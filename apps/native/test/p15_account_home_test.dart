import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/favorites/favorites.dart';
import 'package:stuhelper_native/features/notifications/inbox.dart';

import 'mobile_fixture.dart';
import 'transport.dart';

String _label(String key, [int? count]) {
  final text = dictionaries[const Locale('en', 'US')]![key] ?? key;
  return count == null ? text : text.replaceAll('{count}', '$count');
}

class _Fixture extends MobileFixture {
  _Fixture({super.moderator});
  ResponseBody? Function(String path)? reply;

  @override
  ResponseBody handle(RequestOptions o) {
    final body = reply?.call(o.uri.path);
    if (body == null) return super.handle(o);
    calls.add(o);
    return body;
  }

  int hits(String path) => calls.where((r) => r.uri.path.endsWith(path)).length;
  int get summaries => hits('/moderation/summary');

  Future<void> deny(WidgetTester t) async {
    final denied = expectLater(
      session.api.searchCatalog(q: 'sample'),
      throwsA(isA<DioException>().having(statusOf, 'status', 403)),
    );
    await t.pumpAndSettle();
    await denied;
  }
}

ResponseBody _gate(String missing, {String? feature}) =>
    response({'code': 'eligibility_required'}, status: 403)
      ..headers.addAll({
        'x-eligibility-missing': [missing],
        if (feature != null) 'x-entitlement-feature': [feature],
      });

Future<void> _tap(WidgetTester t, Finder finder) async {
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  await t.tap(finder);
  await t.pumpAndSettle();
}

Map<String, Object?> _notice(
  String kind, {
  String status = 'accessible',
  String code = '',
  String title = 'interaction.like',
}) => {
  'id': sampleId,
  'actor_count': 4,
  'created_at': sampleTime,
  'updated_at': sampleTime,
  'box': 'interaction',
  'kind': 'interaction',
  'source_module': 'catalog',
  'target_id': sampleId,
  'target_kind': kind,
  'target_code': code,
  'target_title': 'Example target',
  'target_status': status,
  'title_key': title,
  'read_at': null,
  'reason_code': '',
  'params': {'school': 'west'},
};

void main() {
  for (final scoped in [false, true]) {
    testWidgets(
      'extension routes preserve chosen parameters without target UUID (scoped=$scoped)',
      (t) async {
        final f = _Fixture();
        await f.mount(
          t,
          extensions: [
            StuHelperNativeExtension(
              id: 'sample',
              routes: {
                'sample': AppRouteMeta(
                  titleKey: 'account.title',
                  schoolSource: scoped
                      ? RouteSchoolSource.resource
                      : RouteSchoolSource.account,
                  view: (_) => const Text('sample target'),
                ),
              },
              resolveNotification: (n) => n.targetKind == 'sample'
                  ? (route: 'sample', params: {'section': 'history'})
                  : null,
            ),
          ],
        );
        final c = t.element(find.byType(ShSchoolPill));
        notificationAction(c, Notification.fromJson(_notice('sample')))!.call();
        await t.pumpAndSettle();
        expect(f.router(t).state.uri.path, '/sample');
        expect(f.router(t).state.uri.queryParameters, {
          'section': 'history',
          if (scoped) 'school': 'west',
        });
      },
    );
  }

  for (final review in [false, true]) {
    testWidgets('guest login resumes only an explicit review ($review)', (
      t,
    ) async {
      final f = MobileFixture(guest: true);
      f.store.values['one'] = 'east';
      await f.mount(t);
      final router = f.router(t);
      if (review) {
        await tapKey(t, 'compose');
        await _tap(t, find.text(_label('compose.review')));
      } else {
        await tapKey(t, 'sign-in');
      }
      expect(router.state.uri.path, '/auth');
      expect(f.session.pendingIntent?.route, review ? 'editor' : null);
      final login = f.session.local('demo', 'test');
      await t.pumpAndSettle();
      await login;
      expect(
        router.state.uri.toString(),
        review ? '/editor?school=east' : '/campus',
      );
      expect(f.session.pendingIntent, isNull);
    });
  }

  testWidgets(
    'home groups equivalent refusals and only retries the selected group',
    (t) async {
      final f = _Fixture();
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(400, 2200);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      var granted = false;
      f.reply = (path) {
        if (path.endsWith('/next-class-day') && !granted) {
          return _gate('b, a, a');
        }
        if (path.endsWith('/courses') && !granted) return _gate('a,b');
        if (path.endsWith('/east/resources')) return _gate('a');
        return null;
      };
      await f.mount(
        t,
        extensions: [
          StuHelperNativeExtension(
            id: 'sample',
            errorActionBuilder: (_, error, retry) {
              final missing = problemMeta(error)?.eligibilityMissing;
              if (missing == null) return const SizedBox.shrink();
              return TextButton(
                onPressed: retry,
                child: Text(
                  'Steps: ${(missing.toSet().toList()..sort()).join(",")}',
                ),
              );
            },
          ),
        ],
      );
      expect(find.byType(ShEligibilityBanner), findsNWidgets(2));
      expect(find.text('Study group'), findsOneWidget);
      expect(find.text(_label('groups.title')), findsOneWidget);
      await _tap(t, find.text(_label('mobile.verify')).last);
      expect(find.text('Steps: a'), findsOneWidget);
      f.router(t).pop();
      await t.pumpAndSettle();
      await _tap(t, find.text(_label('mobile.verify')).first);
      expect(find.text('Steps: a,b'), findsOneWidget);
      expect(f.hits('/next-class-day'), 1);
      expect(f.hits('/courses'), 1);
      expect(f.hits('/resources'), 1);
      granted = true;
      await _tap(t, find.text('Steps: a,b'));
      f.router(t).pop();
      await t.pumpAndSettle();
      expect(f.hits('/next-class-day'), 2);
      expect(f.hits('/courses'), 2);
      expect(f.hits('/resources'), 1);
      expect(find.text('Steps: a,b'), findsNothing);
      expect(find.byType(ShEligibilityBanner), findsOneWidget);
      expect(find.text('Discrete Mathematics'), findsOneWidget);
      expect(find.text('Study group'), findsOneWidget);
      await f.session.chooseSchool('west');
      await t.pumpAndSettle();
      expect(f.hits('/west/resources'), 1);
      expect(find.byType(ShEligibilityBanner), findsNothing);
    },
  );

  testWidgets(
    'distinct actions are kept and denied reads stay idle on tab changes',
    (t) async {
      final f = _Fixture()
        ..reply = (path) {
          if (path.endsWith('/next-class-day')) {
            return _gate('a', feature: 'first');
          }
          if (path.endsWith('/courses')) return _gate('a', feature: 'second');
          return null;
        };
      await f.mount(t);
      expect(find.byType(ShEligibilityBanner), findsNWidgets(2));
      await tapKey(t, 'tab-me');
      await tapKey(t, 'tab-campus');
      expect(f.hits('/next-class-day'), 1);
      expect(f.hits('/courses'), 1);
    },
  );

  testWidgets(
    'home does not invent a count during confirmation or retry a denied unread read',
    (t) async {
      final f = _Fixture();
      await f.mount(t);
      final body = StreamController<Uint8List>();
      f.reply = (path) {
        if (path.endsWith('/search')) return response({}, status: 403);
        if (path.endsWith('/session')) {
          return ResponseBody(
            body.stream,
            200,
            headers: {
              'content-type': ['application/json'],
            },
          );
        }
        return null;
      };
      expect(find.text(_label('notifications.unreadCount', 3)), findsNothing);
      expect(
        find.descendant(of: find.byType(ShBadge), matching: find.text('3')),
        findsOneWidget,
      );
      final pending = expectLater(
        f.session.api.searchCatalog(q: 'sample'),
        throwsA(isA<DioException>().having(statusOf, 'status', 403)),
      );
      await t.pumpAndSettle();
      final unknown = f.session.unreadCount.value;
      final oldSchedule = find.text('A · 302').evaluate().length;
      f.dayState = 'unavailable';
      final cards = find
          .descendant(of: find.byType(ShBadge), matching: find.text('3'))
          .evaluate()
          .length;
      final placeholders = find.textContaining('{count}').evaluate().length;
      f.unread = 9;
      body.add(utf8.encode(jsonEncode(principal())));
      unawaited(body.close());
      await t.pumpAndSettle();
      await pending;
      expect(unknown, isNull);
      expect(oldSchedule, 0);
      expect(find.text(_label('schedule.nextUnavailable')), findsOneWidget);
      expect((cards, placeholders), (0, 0));
      expect(find.text(_label('notifications.unreadCount', 9)), findsNothing);
      expect(
        find.descendant(of: find.byType(ShBadge), matching: find.text('9')),
        findsOneWidget,
      );
      expect(f.hits('/unread-count'), 2);
      f.unread = 0;
      final zero = f.session.refreshUnread();
      await t.pumpAndSettle();
      await zero;
      expect(f.session.unreadCount.value, 0);
      expect(find.byType(ShBell), findsOneWidget);
      expect(
        find.descendant(of: find.byType(ShBadge), matching: find.text('0')),
        findsNothing,
      );
      f.reply = (path) =>
          path.endsWith('/unread-count') ? response({}, status: 403) : null;
      final rejected = f.session.refreshUnread();
      await t.pumpAndSettle();
      await rejected;
      expect(f.session.unreadCount.value, isNull);
      expect(f.hits('/unread-count'), 4);
      expect(find.text(_label('error.forbidden')), findsOneWidget);
    },
  );

  for (final hidden in [false, true]) {
    testWidgets(
      'only a visible workbench claims the confirmed scope once (hidden=$hidden)',
      (t) async {
        const grant = Grant(
          permission: 'moderation.decide',
          school: 'west',
          campus: 'north',
          module: 'reviews',
        );
        var grants = [grant];
        var waiting = 7;
        final f = _Fixture()
          ..reply = (path) {
            if (path.endsWith('/session')) {
              return response(principal(grants: grants));
            }
            if (path.endsWith('/search')) return response({}, status: 403);
            if (path.endsWith('/moderation/summary')) {
              return response({
                'waiting': waiting,
                'by_category': <String, Object>{},
                'decided': 0,
                'failed': 0,
                'kinds': <Object>[],
                'modules': <Object>[],
              });
            }
            return null;
          };
        await f.mount(t);
        await tapKey(t, 'tab-me');
        expect(find.text(_label('me.waiting', 7)), findsOneWidget);
        expect(shIcon(ShIconName.bell), findsOneWidget);
        expect(find.text(_label('me.draftNormal')), findsOneWidget);
        expect(find.text(_label('mobile.folders')), findsOneWidget);
        if (hidden) await tapKey(t, 'tab-campus');
        waiting = 0;
        await f.deny(t);
        expect(f.summaries, hidden ? 1 : 2);
        if (hidden) await tapKey(t, 'tab-me');
        expect(find.text(_label('me.waiting', 0)), findsOneWidget);
        f.session.navigation.value++;
        await t.pumpAndSettle();
        expect(f.summaries, 2);
        for (final r in f.calls.where(
          (r) => r.path.endsWith('/moderation/summary'),
        )) {
          expect(r.uri.queryParameters, {
            'school': 'west',
            'campus': 'north',
            'module': 'reviews',
          });
        }
        grants = [
          const Grant(permission: 'moderation.decide', groupId: 'specific'),
        ];
        await f.deny(t);
        expect(shIcon(ShIconName.clipboardCheck), findsNothing);
        expect(f.summaries, 2);
      },
    );
  }

  for (final cover in ['settings', 'notifications']) {
    testWidgets('workbench waits under $cover until the route pops', (t) async {
      final f = _Fixture(moderator: true)
        ..reply = (path) =>
            path.endsWith('/search') ? response({}, status: 403) : null;
      await f.mount(t);
      await tapKey(t, 'tab-me');
      final router = f.router(t);
      await _tap(
        t,
        cover == 'settings' ? shIcon(ShIconName.settings) : find.byType(ShBell),
      );
      await f.deny(t);
      expect(f.summaries, 1);
      router.pop();
      await t.pumpAndSettle();
      expect(f.summaries, 2);
      expect(find.text(_label('me.waiting', 7)), findsOneWidget);
    });
  }

  testWidgets('late waiting response cannot restore a revoked workbench', (
    t,
  ) async {
    final f = _Fixture(moderator: true);
    await f.mount(t);
    await tapKey(t, 'tab-me');
    final lateSummary = StreamController<Uint8List>();
    f.reply = (path) {
      if (path.endsWith('/search')) return response({}, status: 403);
      if (path.endsWith('/moderation/summary')) {
        return ResponseBody(
          lateSummary.stream,
          200,
          headers: {
            'content-type': ['application/json'],
          },
        );
      }
      return null;
    };
    await f.deny(t);
    expect(f.summaries, 2);
    expect(find.text(_label('me.waiting', 7)), findsNothing);
    f.moderator = false;
    await f.deny(t);
    lateSummary.add(
      utf8.encode(
        jsonEncode({
          'waiting': 25,
          'by_category': <String, Object>{},
          'decided': 0,
          'failed': 0,
          'kinds': <Object>[],
          'modules': <Object>[],
        }),
      ),
    );
    unawaited(lateSummary.close());
    await t.pumpAndSettle();
    expect(shIcon(ShIconName.clipboardCheck), findsNothing);
    expect(find.text(_label('me.waiting', 25)), findsNothing);
    expect(f.summaries, 2);
  });

  for (final recovery in [false, true]) {
    testWidgets('403 on waiting stops automatic reads (recovery=$recovery)', (
      t,
    ) async {
      final f = _Fixture(moderator: true);
      f.reply = (path) =>
          path.endsWith('/search') ? response({}, status: 403) : null;
      await f.mount(t);
      if (!recovery) f.summaryStatus = 403;
      await tapKey(t, 'tab-me');
      if (recovery) {
        f.summaryStatus = 403;
        await f.deny(t);
      }
      await tapKey(t, 'tab-campus');
      await tapKey(t, 'tab-me');
      expect(find.text(_label('me.waiting', 7)), findsNothing);
      expect(f.summaries, recovery ? 2 : 1);
      expect(f.hits('/unread-count'), 2);
    });
  }

  testWidgets(
    'default folder is localized in add, list and move, and cannot be edited',
    (t) async {
      final f = _Fixture()
        ..reply = (path) => path.endsWith('/favorites/folders')
            ? response({
                'items': [
                  for (final (i, name) in ['', 'Study'].indexed)
                    {
                      'id': 'f$i',
                      'name': name,
                      'is_default': i == 0,
                      'revision': 1,
                      'sort_order': i,
                    },
                ],
              })
            : null;
      await f.mount(
        t,
        extensions: [
          StuHelperNativeExtension(
            id: 'sample',
            routes: {
              'sample': AppRouteMeta(
                titleKey: 'favorites.add',
                view: (c) => favorite(c, 'course', sampleId),
              ),
            },
          ),
        ],
      );
      final router = f.router(t);
      final name = _label('favorites.default');
      router.go('/sample');
      await t.pumpAndSettle();
      await _tap(t, find.text(_label('favorites.add')).last);
      expect(find.text(name), findsOneWidget);
      expect(find.text('Study'), findsOneWidget);
      router.pop();
      await t.pumpAndSettle();
      router.go('/favorites');
      await t.pumpAndSettle();
      expect(find.text(_label('favorites.rename')), findsNothing);
      expect(find.text(_label('favorites.delete')), findsNothing);
      await _tap(t, find.text(name));
      await _tap(t, find.text('Study').last);
      expect(find.text(_label('favorites.rename')), findsOneWidget);
      expect(find.text(_label('favorites.delete')), findsOneWidget);
      await _tap(t, find.byType(Checkbox).first);
      final move = t.widget<Choice<String>>(find.byType(Choice<String>));
      expect(move.options, {'f0': name});
    },
  );

  for (final status in ['accessible', 'owner_only', 'unavailable']) {
    testWidgets(
      'notification with no route keeps $status and explicit receipts',
      (t) async {
        final notice = _notice('sample', status: status)
          ..['reason_code'] = 'duplicate';
        final f = _Fixture()
          ..reply = (path) => path.endsWith('/notifications')
              ? response({
                  'items': [notice],
                })
              : null;
        await f.mount(t);
        f.router(t).go('/notifications');
        await t.pumpAndSettle();
        final caption = t
            .widget<Text>(
              find
                  .descendant(
                    of: find.byType(ShFeedRow),
                    matching: find.textContaining(' · '),
                  )
                  .first,
            )
            .data!;
        expect(
          find.text(_label('notifications.interaction.like')),
          findsOneWidget,
        );
        expect(t.widget<ShFeedRow>(find.byType(ShFeedRow)).onTap, isNull);
        expect(caption, contains(_label('notifications.count', 4)));
        expect(
          caption,
          contains(_label('violation.categories.duplicate.name')),
        );
        expect(caption.contains('Example target'), status != 'unavailable');
        expect(
          caption.contains(_label('notifications.unavailable')),
          status == 'unavailable',
        );
        expect(
          caption.contains(_label('notifications.ownerOnlyStatus')),
          status == 'owner_only',
        );
        expect(caption, isNot(contains(_label('notifications.ownerOnly'))));
        expect(f.hits('/read'), 0);
        await _tap(t, shIcon(ShIconName.ellipsis));
        await _tap(t, find.text(_label('notifications.markRead')));
        expect(f.hits('/read'), 1);
        expect(f.session.unreadCount.value, 0);
        expect(f.router(t).state.uri.path, '/notifications');
      },
    );
  }

  testWidgets(
    'linked owner-only notifications use the signed-in owner cursor',
    (t) async {
      final notice = _notice(
        'community_post',
        status: 'owner_only',
        code: '3234567890',
      );
      var pages = 0;
      final f = _Fixture()
        ..reply = (path) {
          if (path.endsWith('/notifications')) {
            return response({
              'items': [notice],
            });
          }
          if (path.endsWith('/me/posts')) {
            return response({
              'items': <Object>[],
              if (++pages == 1) 'next_cursor': 'next',
            });
          }
          return null;
        };
      await f.mount(t);
      final router = f.router(t);
      router.go('/notifications');
      await t.pumpAndSettle();
      final caption = t
          .widget<Text>(
            find
                .descendant(
                  of: find.byType(ShFeedRow),
                  matching: find.textContaining(' · '),
                )
                .first,
          )
          .data!;
      expect(caption, contains(_label('notifications.ownerOnly')));
      await _tap(t, find.text(_label('notifications.interaction.like')));
      expect(router.state.uri.path, '/post');
      expect(router.state.uri.queryParameters['mine'], '1');
      expect(f.hits('/read'), 1);
      expect(f.hits('/community/posts/3234567890'), 0);
      expect(
        f.calls
            .where((r) => r.path.endsWith('/me/posts'))
            .map((r) => r.uri.queryParameters['cursor']),
        [null, 'next'],
      );
    },
  );

  testWidgets('role scope is rendered using only the supplied fields', (
    t,
  ) async {
    final notice = _notice('role_binding', title: 'system.role_granted')
      ..['kind'] = 'system'
      ..['params'] = {
        'role_code': 'reader',
        'school': '*',
        'module': 'catalog',
      };
    final f = _Fixture()
      ..reply = (path) => path.endsWith('/notifications')
          ? response({
              'items': [notice],
            })
          : null;
    await f.mount(t);
    f.router(t).go('/notifications');
    await t.pumpAndSettle();
    final caption = t
        .widget<Text>(
          find
              .descendant(
                of: find.byType(ShFeedRow),
                matching: find.textContaining(' · '),
              )
              .first,
        )
        .data!;
    expect(caption, contains('reader'));
    expect(caption, contains(_label('common.all')));
    expect(caption, contains('catalog'));
    expect(caption, isNot(contains(_label('notifications.count', 4))));
  });

  testWidgets(
    'teacher notification opens the projected short code after the read receipt',
    (t) async {
      final n = _notice(
        'teacher_homepage',
        code: '2234567890',
        title: 'teacher_homepage.request_approved',
      );
      final f = _Fixture()
        ..reply = (path) {
          if (path.endsWith('/notifications')) {
            return response({
              'items': [n],
            });
          }
          if (path.endsWith('/catalog/teachers/2234567890')) {
            return response({
              'school': testSchool('west')
                ..remove('campuses')
                ..remove('my_schedule_enabled'),
              'courses': <Object>[],
              'teacher': {
                'id': sampleId,
                'name': 'Sample Teacher',
                'short_code': '2234567890',
                'title': '',
                'avatar_url': '',
                'aliases': <String>[],
                'bio': '',
                'campus_id': null,
                'canonical_id': null,
                'department_id': null,
                'homepage_url': '',
                'created_at': sampleTime,
                'updated_at': sampleTime,
                'revision': 1,
                'status': 'active',
              },
            });
          }
          if (path.endsWith('/west/teachers/2234567890/homepage')) {
            return response({
              'can_manage': false,
              'contacts_available': false,
              'contacts_revealed': false,
              'page_visibility': 'hidden',
              'teacher_id': sampleId,
              'teacher_short_code': '2234567890',
            });
          }
          return null;
        };
      f.capabilities.remove('reviews');
      await f.mount(t);
      final router = f.router(t);
      router.go('/notifications');
      await t.pumpAndSettle();
      final c = t.element(find.byType(ShFeedRow));
      for (final code in ['', sampleId, '0123456789']) {
        expect(
          notificationAction(
            c,
            Notification.fromJson({...n, 'target_code': code}),
          ),
          isNull,
        );
      }
      for (final school in ['', '*', '/west']) {
        final invalid = Notification.fromJson({
          ...n,
          'params': {'school': school},
        });
        expect(notificationAction(c, invalid), isNull);
      }
      await _tap(
        t,
        find.text(_label('notifications.teacher_homepage.request_approved')),
      );
      expect(f.hits('/read'), 1);
      expect(f.session.unreadCount.value, 0);
      expect(router.state.uri.path, '/subject');
      expect(router.state.uri.queryParameters, {
        'kind': 'teacher',
        'code': '2234567890',
        'school': 'west',
      });
      expect(f.hits('/catalog/teachers/2234567890'), 1);
      expect(f.hits('/west/teachers/2234567890/homepage'), 1);
      expect(find.text(_label('teacherHomepage.hiddenNotice')), findsOneWidget);
    },
  );
}
