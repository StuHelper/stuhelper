import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/account/account.dart' as account;
import 'package:stuhelper_native/features/reviews/editor.dart' as review_editor;
import 'package:stuhelper_native/features/moderation/rules.dart';
import 'package:stuhelper_native/features/moderation/triage.dart';
import 'package:stuhelper_native/main.dart';

import 'fixture.dart';
import 'transport.dart';

const spec = KindSpec(
  actions: ['reject', 'hide', 'remove'],
  batchActions: [],
  kind: 'community_post_report',
  module: 'community',
  proposalMode: KindSpecProposalMode.none,
  quickApprove: 'reject',
  quickHide: 'hide',
  quickReject: 'hide',
);
const community = (school: 'east', campus: 'north', module: 'community');
const CardTarget card = (
  scope: community,
  id: 'target',
  revision: 1,
  state: 'published',
  reveal: 'community/posts',
  extra: ['pin', 'lock'],
);
Principal reviewer([String id = '*']) => principal(
  grants: [
    for (final permission in [
      'moderation.decide',
      'groups.moderate',
      'community.author.read',
    ])
      Grant(
        permission: permission,
        campus: 'north',
        school: 'east',
        groupId: id,
      ),
  ],
);

void mobile(WidgetTester tester) {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = const Size(375, 812);
  tester.platformDispatcher.textScaleFactorTestValue = 1.5;
  addTearDown(() {
    tester.view.resetDevicePixelRatio();
    tester.view.resetPhysicalSize();
    tester.platformDispatcher.clearTextScaleFactorTestValue();
  });
}

void main() {
  test('Wiki dismissals need no category, but hiding a page does', () {
    KindSpec wikiKind(String kind) => KindSpec(
      actions: kind == 'wiki_report'
          ? ['reject', 'hide']
          : ['approve', 'reject'],
      batchActions: const [],
      kind: kind,
      module: 'wiki',
      proposalMode: kind == 'wiki_report'
          ? KindSpecProposalMode.none
          : KindSpecProposalMode.replace,
      quickApprove: '',
      quickHide: '',
      quickReject: kind == 'wiki_submit' ? 'reject' : '',
    );
    final report = wikiKind('wiki_report');
    expect(needsCategory('reject', report, 'wiki'), isFalse);
    expect(needsCategory('reject', wikiKind('wiki_submit'), 'wiki'), isFalse);
    expect(needsCategory('hide', report, 'wiki'), isTrue);
  });

  test('Wiki queue grants retain the section boundary', () {
    const id = 'wiki.00000000-1111-2222-3333-444444444444';
    const grant = Grant(
      permission: 'moderation.decide',
      module: 'wiki',
      school: 'east',
      groupId: id,
    );
    const scope = (school: 'east', campus: '', module: 'wiki');
    final user = principal(grants: [grant]);
    expect(queueGrant(grant), isTrue);
    for (final school in ['east', 'west']) {
      expect(moderationScopes(user, school).single, (
        school: 'east',
        campus: '',
        module: 'wiki',
        groupId: id,
      ));
    }
    expect(allows(user, grant.permission, scope, groupId: id), isTrue);
    expect(allows(user, grant.permission, scope), isFalse);
    expect(
      allows(
        user,
        grant.permission,
        scope,
        groupId: 'wiki.00000000-1111-2222-3333-444444444445',
      ),
      isFalse,
    );
  });
  test('school, campus, module, group id and quick-approve semantics', () {
    const CardTarget group = (
      scope: (module: 'groups', school: 'east', campus: 'north'),
      id: 'target',
      revision: 1,
      state: 'published',
      reveal: null,
      extra: ['archive'],
    );
    final scoped = reviewer('target');
    expect(group.direct(scoped), isTrue);
    expect(group.direct(reviewer('other')), isFalse);
    expect(group.decide(scoped), isFalse);
    expect(card.canReveal(scoped), isFalse);
    expect(card.canReveal(reviewer()), isTrue);
    expect(card.decide(reviewer()), isTrue);
    for (final scope in [
      (school: 'west', campus: 'north', module: 'groups'),
      (school: 'east', campus: 'south', module: 'groups'),
    ]) {
      expect(
        allows(scoped, 'groups.moderate', scope, groupId: 'target'),
        isFalse,
      );
    }
    expect(
      card.decide(
        principal(
          grants: [
            const Grant(permission: 'moderation.decide', module: 'reviews'),
          ],
        ),
      ),
      isFalse,
    );
    bool valid(
      String action,
      String reason, {
      ViolationCategory? category,
      bool admin = false,
    }) => validDecision(
      user: admin ? principal(admin: true) : scoped,
      actions: spec.actions,
      action: action,
      module: 'community',
      reason: reason,
      kind: spec,
      category: category,
    );
    expect(valid('reject', 'reason'), isTrue);
    expect(valid('reject', ' '), isFalse);
    expect(valid('hide', 'reason'), isFalse);
    expect(valid('hide', '', admin: true), isFalse);
    expect(valid('reject', '', admin: true), isTrue);
    expect(ViolationCategory.values, hasLength(24));
    for (final category in ViolationCategory.values) {
      expect(valid('hide', 'reason', category: category), isTrue);
    }
    expect(needsCategory('hide', null, 'community'), isFalse);
    expect(needsCategory('hide', null, 'reviews'), isTrue);
  });

  testWidgets(
    'real router, eight locales, interpolation, RTL and 150% text scale',
    (tester) async {
      mobile(tester);
      final browser = TestBrowser();
      final vault = MemoryVault();
      final adapter = Transport((o) {
        if (o.path.endsWith('capabilities')) {
          return response({
            'enabled': ['auth.local', 'auth.oidc', 'catalog'],
            'version': 'test',
          });
        }
        if (o.path.endsWith('/tokens')) return response(tokens('test'));
        if (o.path.endsWith('/session')) return response(principal());
        return response([]);
      });
      final container = ProviderContainer(
        overrides: [
          sessionProvider.overrideWith(
            () => SessionController(
              schoolStore: MemorySchools(),
              adapter: adapter,
              vault: vault,
              browser: browser,
              receiver: browser,
            ),
          ),
        ],
      );
      addTearDown(container.dispose);
      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: const StuHelperApp(),
        ),
      );
      await tester.pumpAndSettle();
      final s = container.read(sessionProvider.notifier);
      await tester.pump(const Duration(seconds: 1));
      expect(
        s.capabilities,
        contains('auth.local'),
        reason: s.loginError.value,
      );
      await tester.tap(find.byKey(const ValueKey('sign-in')));
      await tester.pumpAndSettle();
      expect(dictionaries, hasLength(8));
      for (final entry in dictionaries.entries) {
        s.language(entry.key);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        final context = tester.element(find.byType(Scaffold).first);
        expect(context.tr('error.not_found'), entry.value['error.not_found']);
        expect(
          context.tr('notifications.unreadCount', {'count': 37}),
          contains('37'),
        );
        expect(MediaQuery.textScalerOf(context).scale(20), 30);
        expect(
          Directionality.of(context),
          entry.key.languageCode == 'ar'
              ? TextDirection.rtl
              : TextDirection.ltr,
        );
        expect(
          find.text(entry.value['auth.username']!),
          findsOneWidget,
          reason: tester
              .widgetList<Text>(find.byType(Text))
              .map((t) => t.data)
              .join('|'),
        );
      }
      final login = s.local('demo', 'example');
      await tester.pumpAndSettle();
      await login;
      await tester.pumpAndSettle();
      expect(find.byType(StatefulNavigationShell), findsOneWidget);
      await tester.tap(find.byKey(const ValueKey('tab-me')));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      await tester.runAsync(s.logout);
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('sign-in')), findsOneWidget);
    },
  );

  testWidgets(
    'failed login preserves the form and disables resubmission while busy',
    (tester) async {
      final finish = Completer<void>();
      final browser = TestBrowser();
      final s = SessionController(
        schoolStore: MemorySchools(),
        vault: MemoryVault(),
        browser: browser,
        receiver: browser,
        adapter: Transport((o) async {
          if (o.path.endsWith('capabilities')) {
            return response(
              {
                'enabled': ['auth.local'],
                'version': 'test',
              },
              tag: '"caps"',
              cache: 'public, max-age=0, must-revalidate',
            );
          }
          expect(o.path, endsWith('/tokens'));
          await finish.future;
          return response({'code': 'unauthorized'}, status: 401);
        }),
      );
      await tester.pumpWidget(
        ProviderScope(
          overrides: [sessionProvider.overrideWith(() => s)],
          child: const StuHelperApp(),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('sign-in')));
      await tester.pumpAndSettle();
      final epoch = s.sessionEpoch;
      final button = find.byType(FilledButton);
      await tester.enterText(find.byType(TextFormField).first, 'demo');
      await tester.enterText(find.byType(TextFormField).last, 'wrong');
      final width = tester.getSize(button).width;
      await tester.tap(button);
      await tester.pump(const Duration(milliseconds: 150));
      expect(tester.getSize(button).width, width);
      expect(
        find.descendant(
          of: button,
          matching: find.byType(CircularProgressIndicator),
        ),
        findsOneWidget,
      );
      expect(s.sessionEpoch, epoch);
      expect(find.text('demo'), findsOneWidget);
      expect(tester.widget<FilledButton>(button).onPressed, isNull);
      finish.complete();
      await tester.pumpAndSettle();
      expect(s.sessionEpoch, epoch);
      expect(find.text('demo'), findsOneWidget);
      expect(tester.widget<FilledButton>(button).onPressed, isNotNull);
      expect(s.loginError.value, 'error.unauthorized');
      expect(
        find.text(tester.element(button).tr('error.unauthorized')),
        findsWidgets,
      );
    },
  );

  testWidgets('Wiki filters load both schools and skip empty translations', (
    tester,
  ) async {
    const id = '00000000-1111-2222-3333-444444444444';
    final requested = <String>[];
    final s = controller(
      Transport((o) {
        final path = o.uri.path;
        if (path.endsWith('/session')) {
          return response(
            principal(
              grants: [
                for (final school in ['east', 'west'])
                  Grant(
                    permission: 'moderation.decide',
                    module: 'wiki',
                    school: school,
                    groupId: 'wiki.$id',
                  ),
              ],
            ),
          );
        }
        if (path.endsWith('/summary')) {
          return response(
            const ModerationSummary(
              byCategory: {},
              decided: 0,
              failed: 0,
              kinds: [],
              modules: ['wiki'],
              waiting: 0,
            ),
          );
        }
        if (path.endsWith('/tasks')) return response({'items': <Object>[]});
        requested.add(path);
        return response({
          'items': [
            {
              'id': id,
              'slug': 'library',
              'names': {
                'en-US': '',
                'zh-CN': path.contains('/east/') ? '指南' : '',
              },
            },
          ],
        }, cache: 'no-store');
      }),
    );
    s.capabilities = ['moderation'];
    s.http.access = 'demo';
    s.http.changeSchool('east');
    s.http.locale = 'en-US';
    await tester.runAsync(s.recheck);
    await tester.pumpWidget(
      AppScope(
        session: s,
        child: MaterialApp(
          locale: const Locale('en', 'US'),
          supportedLocales: dictionaries.keys,
          localizationsDelegates: const [
            StuHelperLocalizationsDelegate(),
            ...GlobalMaterialLocalizations.delegates,
          ],
          home: const ModerationTriageScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      requested,
      unorderedEquals([
        for (final school in ['east', 'west'])
          '/api/v1/admin/schools/$school/wiki/moderation/sections',
      ]),
    );
    final filter = tester.widget<Choice<QueueScope>>(
      find.byType(Choice<QueueScope>),
    );
    expect(
      filter.options.values,
      orderedEquals([endsWith(' · 指南'), endsWith(' · library')]),
    );
  });

  testWidgets(
    'author-only access opens audited attribution without a task lookup',
    (tester) async {
      final session = controller(
        Transport((o) {
          expect(o.path, '/api/v1/auth/session');
          return response(
            principal(
              grants: const [Grant(permission: 'community.author.read')],
            ),
          );
        }),
      );
      session.capabilities = ['moderation'];
      session.http.access = 'demo';
      await tester.runAsync(session.recheck);
      await tester.pumpWidget(
        AppScope(
          session: session,
          child: MaterialApp(
            locale: const Locale('en', 'US'),
            supportedLocales: dictionaries.keys,
            localizationsDelegates: const [
              StuHelperLocalizationsDelegate(),
              ...GlobalMaterialLocalizations.delegates,
            ],
            home: const QuickModerationSheet(target: card),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Reveal author'), findsOneWidget);
      expect(find.byType(ChoiceChip), findsNothing);
      expect(find.byType(FilledButton), findsNothing);
    },
  );

  for (final quick in [false, true]) {
    testWidgets(
      '${quick ? 'QuickModerationSheet' : 'ModerationTriageScreen'}: conflict reload, audited reveal, pause and large text',
      (tester) async {
        mobile(tester);
        var details = 0, decisions = 0, reveals = 0;
        final queries = <Map<String, String>>[];
        final s = controller(
          Transport((o) {
            final path = o.uri.path;
            if (path.endsWith('/session')) return response(reviewer());
            if (path.endsWith('/summary')) {
              return response({
                'waiting': 1,
                'decided': 0,
                'failed': 0,
                'by_category': <String, int>{},
                'kinds': [spec],
                'modules': ['community'],
              });
            }
            if (path.endsWith('/author-reveal')) {
              reveals++;
              expect((jsonDecode(o.data as String) as Map)['reason'], 'audit');
              return response({
                'username': 'hidden',
                'user_id': 'u',
                'display_name': 'Private',
              });
            }
            if (path.endsWith('/decisions')) {
              decisions++;
              expect((o.data as Map)['action'], 'reject');
              expect(o.headers['Idempotency-Key'], isNotEmpty);
              return response({'code': 'conflict'}, status: 409);
            }
            final task = <String, Object?>{
              'id': 'task',
              'target_id': 'target',
              'revision': details + 1,
              'target_revision': 1,
              'school': 'east',
              'campus': 'north',
              'module': 'community',
              'group_id': '*',
              'state': 'waiting',
              'content_kind': spec.kind,
              'ticket_no': 'test',
              'reason': 'test',
              'decision_action': '',
              'decision_reason': '',
              'category': 'spam',
              'created_at': '2026-01-01T00:00:00Z',
              'updated_at': '2026-01-01T00:00:00Z',
            };
            if (path.endsWith('/tasks')) {
              queries.add(o.uri.queryParameters);
              return response({
                'items': [task],
              });
            }
            details++;
            return response({
              ...task,
              'preview': {
                'state': 'published',
                'title': 'Task $details',
                'short_code': '1',
                'body': 'Sensitive',
                'author_reveal_permission': 'community.author.read',
                'author_reveal_path':
                    '/api/v1/admin/community/posts/target/author-reveal',
              },
            });
          }),
        );
        s.http.access = 'test';
        s.http.changeSchool('east');
        await tester.runAsync(s.recheck);
        expect(routes['triage']!.allows(s), isFalse);
        s.capabilities = ['moderation'];
        expect(routes['triage']!.allows(s), isTrue);
        await tester.pumpWidget(
          AppScope(
            session: s,
            child: MaterialApp(
              locale: const Locale('en', 'US'),
              supportedLocales: dictionaries.keys,
              localizationsDelegates: const [
                StuHelperLocalizationsDelegate(),
                ...GlobalMaterialLocalizations.delegates,
              ],
              home: quick
                  ? const QuickModerationSheet(target: card)
                  : const ModerationTriageScreen(),
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expect(queries.single['target_id'], quick ? 'target' : null);
        expect(find.text('Task 1'), findsOneWidget);
        Future<void> tap(Finder finder) async {
          await tester.ensureVisible(finder);
          await tester.pumpAndSettle();
          await tester.tap(finder);
          await tester.pumpAndSettle();
        }

        await tap(find.widgetWithText(TextButton, 'Reject'));
        expect(decisions, 0);
        expect(
          tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
          isNull,
        );
        await tester.enterText(find.byType(TextFormField).last, 'audit');
        await tester.pumpAndSettle();
        expect(
          tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
          isNotNull,
        );
        await tap(find.byType(FilledButton));
        await tap(find.byType(FilledButton).last);
        expect(decisions, 1);
        expect(details, 2);
        await tester.pump(const Duration(seconds: 5));
        await tester.pumpAndSettle();
        expect(find.text('Task 2'), findsOneWidget);
        await tap(find.text('Hide').first);
        expect(find.byType(Choice<ViolationCategory>), findsOneWidget);
        await tester.enterText(find.byType(TextFormField).last, 'audit');
        await tester.pumpAndSettle();
        expect(
          tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
          isNull,
        );
        await tap(find.text('Reveal author'));
        await tap(find.byType(FilledButton).last);
        expect(reveals, 1);
        expect(find.text('Private @hidden'), findsOneWidget);
        s.didChangeAppLifecycleState(AppLifecycleState.paused);
        await tester.pumpAndSettle();
        expect(find.text('Private @hidden'), findsNothing);
        expect(find.text('Task 2'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  }

  testWidgets(
    'profile omits avatar_url on PATCH after uploaded avatar is approved',
    (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(800, 2200);
      addTearDown(() {
        tester.view.resetDevicePixelRatio();
        tester.view.resetPhysicalSize();
      });
      Map<String, Object?>? patchBody;
      final profileJson = <String, Object?>{
        'username': 'member',
        'display_name': 'Demo member',
        'avatar_url': '/api/v1/users/member/avatar',
        'avatar_asset_id': '01950000-0000-7000-8000-000000000001',
        'avatar_review_state': '',
        'display_name_review_state': '',
        'profile_revision': 2,
        'bio': 'Initial bio',
        'preferred_school': 'east',
        'preferred_locale': 'en-US',
        'privacy_settings': {
          'show_avatar': true,
          'show_bio': true,
          'show_school': true,
          'show_badge': true,
          'show_department': true,
          'show_grade': false,
          'show_reviews': true,
          'show_resources': true,
        },
        'group_card_consent': {
          'school': false,
          'grade': false,
          'department': false,
          'name': false,
          'student_id': false,
          'gender': false,
          'nickname': false,
        },
        'username_changed_at': null,
        'closure_effective_at': null,
      };
      final s = controller(
        Transport((o) {
          final path = o.uri.path;
          if (path.endsWith('/session')) return response(principal());
          if (path.endsWith('/profile/me') && o.method == 'GET') {
            return response(profileJson);
          }
          if (path.endsWith('/profile/me') && o.method == 'PATCH') {
            patchBody = Map<String, Object?>.from(o.data as Map);
            if (patchBody!['expected_revision'] == 3) {
              profileJson['bio'] = 'Remote edit';
              profileJson['profile_revision'] = 4;
              return response({'code': 'conflict'}, status: 409);
            }
            return response({
              ...profileJson,
              'profile_revision': 3,
              'bio': patchBody!['bio'],
            });
          }
          return response({});
        }),
      );
      s.http.access = 'test';
      s.http.changeSchool('west');
      await tester.runAsync(s.recheck);
      final router = GoRouter(
        routes: [
          GoRoute(
            path: '/',
            builder: (c, _) => Scaffold(
              body: SingleChildScrollView(child: account.profile(c)),
            ),
          ),
        ],
      );
      addTearDown(router.dispose);
      await tester.pumpWidget(
        AppScope(
          session: s,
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
      // External avatar input must start empty when a hosted avatar_asset_id is active.
      final avatarField = tester.widget<TextFormField>(
        find.byType(TextFormField).at(1),
      );
      expect(avatarField.initialValue, '');
      await tester.enterText(find.byType(TextFormField).at(2), 'Updated bio');
      final saveBtn = find.byType(FilledButton);
      await tester.tap(saveBtn);
      await tester.pumpAndSettle();
      expect(patchBody, isNotNull);
      expect(patchBody!.containsKey('username'), isFalse);
      expect(patchBody!.containsKey('preferred_school'), isFalse);
      expect(patchBody!['bio'], 'Updated bio');
      expect(patchBody!['expected_revision'], 2);
      await tester.tap(saveBtn);
      await tester.pumpAndSettle();
      expect(patchBody!['expected_revision'], 3);
      expect(find.text('Remote edit'), findsOneWidget);
      expect(find.text('Data changed. Refresh and try again.'), findsOneWidget);
      await tester.tap(saveBtn);
      await tester.pumpAndSettle();
      expect(patchBody!['expected_revision'], 4);
      expect(patchBody!.containsKey('avatar_url'), isFalse);
      expect(tester.takeException(), isNull);
    },
  );

  for (final verified in [false, true]) {
    testWidgets(
      'M4: review editor locks enrollment only when enrollment_verified=$verified even if enrollment_sync_active is true',
      (tester) async {
        final s = controller(
          Transport((o) {
            final path = o.uri.path;
            if (path.endsWith('/session')) return response(principal());
            if (path.endsWith('/reviews/presentation')) {
              return response({
                'rating_texts': <String, String>{},
                'revision': 0,
                'global_revision': 0,
              });
            }
            if (path.endsWith('/reviews/composer')) {
              return response({
                'eligible': true,
                'target_id': 'course-1',
                'terms': [
                  {
                    'id': 'term-1',
                    'school_id': 'school-1',
                    'code': '2026S',
                    'name': '2026 Spring',
                    'starts_on': '2026-03-01',
                    'ends_on': '2026-07-01',
                    'status': 'active',
                    'revision': 1,
                  },
                ],
                'teachers': <Object>[],
                'term_teacher_ids': <String, List<String>>{},
                'draft_ids': <String>[],
                'entry_ids': <String>[],
                'enrolled_teacher_ids': <String>[],
                'enrollment_status': verified ? 'enrolled' : 'unknown',
                'enrollment_verified': verified,
                'enrollment_sync_active': true,
              });
            }
            return response({});
          }),
        );
        s.http.access = 'test';
        await tester.runAsync(s.recheck);
        final router = GoRouter(
          initialLocation: '/?kind=course&id=course-1&school=east',
          routes: [
            GoRoute(
              path: '/',
              builder: (c, _) => Scaffold(
                body: SingleChildScrollView(child: review_editor.editor(c)),
              ),
            ),
          ],
        );
        addTearDown(router.dispose);
        await tester.pumpWidget(
          AppScope(
            session: s,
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
        final en = dictionaries[const Locale('en', 'US')]!;
        final verifiedHint = en['academic.enrollment.verifiedHint']!;
        final enrollmentLabel = en['academic.enrollment.label']!;
        if (verified) {
          expect(find.textContaining(verifiedHint), findsOneWidget);
          expect(find.text(enrollmentLabel), findsNothing);
        } else {
          expect(find.textContaining(verifiedHint), findsNothing);
          expect(find.text(enrollmentLabel), findsOneWidget);
        }
        expect(tester.takeException(), isNull);
      },
    );
  }
}
