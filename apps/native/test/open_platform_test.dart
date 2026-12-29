import 'dart:async';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/account/grants.dart';

import 'fixture.dart';
import 'mobile_fixture.dart' show MobileFixture;
import 'transport.dart';

const _apps = '/api/v1/me/developer-apps';
const _hooks = '$_apps/demo/webhooks';
const _notices = '$_apps/demo/notices';
const _auth = '/api/v1/oauth/authorize';
const _stamp = '2026-06-12T12:00:00Z';
const _callback = 'https://app.example.org/cb?view=welcome';
const _query = {
  'client_id': 'shc_example',
  'redirect_uri': _callback,
  'response_type': 'code',
  'scope': 'profile:read catalog:read',
  'state': '  state+value  ',
  'code_challenge': 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  'code_challenge_method': 'S256',
};
const _preview = {
  'app_id': 'demo',
  'client_id': 'shc_example',
  'name': 'Campus Notes',
  'description': 'Independent app',
  'homepage_url': '',
  'redirect_uri': _callback,
  'state': '  state+value  ',
  'requested_scopes': ['profile:read', 'catalog:read'],
  'already_granted_scopes': <String>[],
};
const _app = <String, Object>{
  'id': 'demo',
  'owner_id': 'one',
  'client_id': 'shc_example',
  'name': 'Campus Notes',
  'description': 'Student planner',
  'homepage_url': '',
  'client_type': 'confidential',
  'secret_prefix': 'demo_',
  'allowed_scopes': ['profile:read', 'catalog:read'],
  'grant_types': ['authorization_code', 'refresh_token'],
  'redirect_uris': [_callback],
  'daily_quota': 200,
  'state': 'active',
  'decision_reason': '',
  'revision': 7,
  'created_at': _stamp,
  'updated_at': _stamp,
};
const _hook = <String, Object>{
  'id': 'hook',
  'app_id': 'demo',
  'url': 'https://hooks.example.org/updates',
  'description': 'Endpoint',
  'events': ['webhook.test', 'oauth.grant.revoked'],
  'secret_prefix': 'hook_',
  'enabled': true,
  'revision': 5,
  'created_at': _stamp,
  'updated_at': _stamp,
};
const _delivery = <String, Object>{
  'id': 'attempt',
  'webhook_id': 'hook',
  'app_id': 'demo',
  'event_type': 'webhook.test',
  'status': 'pending',
  'attempt_count': 0,
  'http_status': 0,
  'error_code': '',
  'created_at': _stamp,
};

String _label(String key) =>
    dictionaries[const Locale('en', 'US')]![key] ?? key;
Finder _find(String key) => find.text(_label(key));

Future<void> _tap(WidgetTester t, String key) async {
  final target = _find(key).last;
  await t.ensureVisible(target);
  await t.pumpAndSettle();
  await t.tap(target);
  await t.pumpAndSettle();
}

Future<void> _fill(WidgetTester t, String key, String value) async {
  final field = find.widgetWithText(TextFormField, _label(key));
  await t.ensureVisible(field);
  await t.enterText(field, value);
  await t.pumpAndSettle();
}

class _Browser extends TestBrowser {
  final openedUris = <Uri>[];
  @override
  Future<void> open(Uri uri) async => openedUris.add(uri);
}

class _Platform {
  _Platform(this.handle);
  final FutureOr<ResponseBody> Function(RequestOptions) handle;
  final calls = <RequestOptions>[];
  final browser = _Browser();
  late final session = controller(
    Transport((o) {
      if (o.uri.path.endsWith('/auth/session')) return response(principal());
      calls.add(o);
      return handle(o);
    }),
    browser: browser,
  );
  late final GoRouter router;

  Future<void> mount(
    WidgetTester t, {
    String path = '/developerApps',
    bool member = true,
    bool enabled = true,
  }) async {
    if (enabled) session.capabilities = ['open_platform'];
    if (member) {
      session.http.access = 'test';
      await t.runAsync(session.recheck);
    }
    router = GoRouter(
      initialLocation: path,
      routes: [
        for (final view in {
          '/developerApps': developerApps,
          '/grants': grants,
          '/oauthAuthorize': oauthAuthorize,
        }.entries)
          GoRoute(
            path: view.key,
            builder: (context, state) {
              final sliver = view.key == '/developerApps';
              final body = NativeRouteBody(
                key: ValueKey(state.uri),
                schoolScoped: false,
                sensitive: true,
                protectedContent: false,
                sliver: sliver,
                builder: view.value,
              );
              return Scaffold(
                body: CustomScrollView(slivers: [sliver ? body : box(body)]),
              );
            },
          ),
      ],
    );
    addTearDown(router.dispose);
    await t.pumpWidget(
      AppScope(
        session: session,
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
    await t.pumpAndSettle();
  }
}

String _location([Map<String, String> query = _query]) =>
    Uri(path: '/oauthAuthorize', queryParameters: query).toString();
String _redirect({bool deny = false}) => Uri.parse(_callback)
    .replace(
      queryParameters: {
        'view': 'welcome',
        'state': _query['state']!,
        if (deny) 'error': 'access_denied' else 'code': 'once',
      },
    )
    .toString();

void main() {
  for (final member in [false, true]) {
    testWidgets(
      'no OAuth requests without membership and capability ($member)',
      (t) async {
        final f = _Platform((o) => response(_preview));
        await f.mount(t, path: _location(), member: member, enabled: !member);
        expect(f.calls, isEmpty);
        expect(_find('openPlatform.authorize.approve'), findsNothing);
      },
    );
  }

  testWidgets('invalid or ambiguous requests never reach preview', (t) async {
    final f = _Platform((o) => response(_preview));
    await f.mount(t, path: '${_location()}&state=duplicate');
    for (final variant in [
      {'code_challenge_method': 'plain'},
      {'code_challenge': 'short'},
      {'state': 'short'},
      {'response_type': 'token'},
      {'redirect_uri': 'http://example.org/cb'},
      {'redirect_uri': 'https://user@app.example.org/cb'},
      {'redirect_uri': 'https://app.example.org/cb#fragment'},
    ]) {
      expect(_find('openPlatform.authorize.invalidParams'), findsOneWidget);
      f.router.go(_location({..._query, ...variant}));
      await t.pumpAndSettle();
    }
    expect(f.calls, isEmpty);
    expect(f.browser.openedUris, isEmpty);
  });

  for (final deny in [false, true]) {
    testWidgets(
      'OAuth keeps state, binds scope selection and returns the explicit decision ($deny)',
      (t) async {
        final f = _Platform(
          (o) => o.method == 'GET'
              ? response(_preview)
              : response({'redirect_to': _redirect(deny: deny)}),
        );
        await f.mount(t, path: _location());
        expect(f.calls.single.uri.path, '$_auth/preview');
        expect(f.calls.single.uri.queryParameters, _query);
        expect(f.browser.openedUris, isEmpty);
        expect(find.text('Campus Notes'), findsOneWidget);
        await _tap(t, 'openPlatform.scopes.catalog:read');
        if (deny) {
          await _tap(t, 'openPlatform.scopes.profile:read');
          expect(
            t
                .widget<FilledButton>(
                  find.widgetWithText(
                    FilledButton,
                    _label('openPlatform.authorize.approve'),
                  ),
                )
                .onPressed,
            isNull,
          );
        }
        await _tap(
          t,
          deny
              ? 'openPlatform.authorize.deny'
              : 'openPlatform.authorize.approve',
        );
        expect(f.calls.last.uri.path, _auth);
        expect(f.calls.last.data, {
          ..._query,
          'decision': deny ? 'deny' : 'approve',
          if (!deny) 'granted_scopes': ['profile:read'],
        });
        expect(f.browser.openedUris.single, Uri.parse(_redirect(deny: deny)));
        expect(_find('openPlatform.authorize.approve'), findsNothing);
        expect(find.textContaining('once'), findsNothing);
      },
    );
  }

  testWidgets(
    'wrong callback, wrong state and uncertain outcome never resend',
    (t) async {
      for (final result in [
        response({
          'redirect_to': _redirect().replaceFirst(
            'app.example.org',
            'other.example.org',
          ),
        }),
        response({'redirect_to': _redirect().replaceFirst('welcome', 'other')}),
        response({'redirect_to': _redirect().replaceFirst('state', 'broken')}),
        response({'redirect_to': _redirect(deny: true)}),
        response({'redirect_to': '${_redirect()}#unsafe'}),
        response({}, status: 503),
      ]) {
        final f = _Platform(
          (o) => o.method == 'GET' ? response(_preview) : result,
        );
        await f.mount(t, path: _location());
        await _tap(t, 'openPlatform.authorize.approve');
        expect(f.browser.openedUris, isEmpty);
        expect(f.calls, hasLength(2));
        expect(_find('openPlatform.authorize.approve'), findsNothing);
        if (result.statusCode == 503) {
          expect(_find('openPlatform.authorize.uncertainHint'), findsOneWidget);
        }
        await t.pumpWidget(const SizedBox.shrink());
      }
    },
  );

  testWidgets(
    'resolving the initial school preserves an in-flight OAuth decision',
    (t) async {
      final pending = Completer<ResponseBody>();
      final f = _Platform(
        (o) => o.method == 'GET' ? response(_preview) : pending.future,
      );
      await f.mount(t, path: _location());
      final approve = _find('openPlatform.authorize.approve');
      await t.ensureVisible(approve);
      await t.tap(approve);
      await t.pump(const Duration(milliseconds: 100));
      final decision = f.calls.singleWhere((o) => o.method == 'POST');
      f.session.http.changeSchool('east');
      await t.pump();
      expect(decision.cancelToken!.isCancelled, isFalse);
      pending.complete(response({'redirect_to': _redirect()}));
      await t.pumpAndSettle();
      expect(f.calls, hasLength(2));
      expect(f.browser.openedUris, [Uri.parse(_redirect())]);
    },
  );

  testWidgets('late OAuth response after leaving never invokes the browser', (
    t,
  ) async {
    final pending = Completer<ResponseBody>();
    final f = _Platform(
      (o) => o.method == 'GET' ? response(_preview) : pending.future,
    );
    await f.mount(t, path: _location());
    final approve = _find('openPlatform.authorize.approve');
    await t.ensureVisible(approve);
    await t.tap(approve);
    await t.tap(approve);
    await t.pump(const Duration(milliseconds: 100));
    expect(f.calls.where((o) => o.method == 'POST'), hasLength(1));
    f.router.go('/oauthAuthorize?state=expired');
    await t.pumpAndSettle();
    expect(f.calls.last.cancelToken?.isCancelled, isTrue);
    pending.complete(response({'redirect_to': _redirect()}));
    await t.pumpAndSettle();
    expect(f.browser.openedUris, isEmpty);
    expect(_find('openPlatform.authorize.invalidParams'), findsOneWidget);
  });

  testWidgets(
    'create validates callbacks, retries with original key, clears one-time secret',
    (t) async {
      var created = false;
      final writes = <RequestOptions>[];
      final f = _Platform((o) {
        if (o.method == 'GET') {
          return response({
            'items': [if (created) _app],
          });
        }
        writes.add(o);
        if (writes.length == 1) return response({}, status: 503);
        created = true;
        return response({..._app, 'client_secret': 'synthetic-test-value'});
      });
      await f.mount(t);
      expect(_find('openPlatform.authorize.title'), findsOneWidget);
      await _tap(t, 'openPlatform.developers.createApp');
      await _fill(t, 'openPlatform.fields.name', '  Campus Notes  ');
      await _fill(
        t,
        'openPlatform.fields.redirectUris',
        'http://remote.example.org/cb',
      );
      await _tap(t, 'openPlatform.developers.createApp');
      expect(writes, isEmpty);
      await _fill(t, 'openPlatform.fields.redirectUris', _callback);
      await _tap(t, 'openPlatform.developers.createApp');
      expect(_find('common.uncertain'), findsOneWidget);
      await _tap(t, 'common.retryOriginal');
      expect(writes, hasLength(2));
      expect(writes.first.data, {
        'name': 'Campus Notes',
        'client_type': 'confidential',
        'grant_types': ['authorization_code', 'refresh_token'],
        'allowed_scopes': ['profile:read', 'catalog:read'],
        'redirect_uris': [_callback],
      });
      expect(writes.last.data, writes.first.data);
      expect(writes.first.headers['Idempotency-Key'], isNotEmpty);
      expect(
        writes.last.headers['Idempotency-Key'],
        writes.first.headers['Idempotency-Key'],
      );
      expect(find.text('synthetic-test-value'), findsNothing);
      await _tap(t, 'openPlatform.developers.showSecret');
      expect(find.text('synthetic-test-value'), findsOneWidget);
      f.session.http.changeSchool('east');
      await t.pumpAndSettle();
      expect(find.text('synthetic-test-value'), findsOneWidget);
      f.session.foreground.value = false;
      f.session.clearSensitive();
      await t.pumpAndSettle();
      f.session.foreground.value = true;
      await t.pumpAndSettle();
      expect(
        find.text('synthetic-test-value', skipOffstage: false),
        findsNothing,
      );
      expect(_find('openPlatform.developers.showSecret'), findsNothing);
    },
  );

  testWidgets(
    'application edits keep the displayed revision; rotation replay and revocation refresh the list',
    (t) async {
      var app = _app;
      final f = _Platform((o) {
        if (o.method == 'GET') {
          return response({
            'items': [app],
          });
        }
        if (o.method == 'PATCH') {
          app = {...app, 'name': 'Revised', 'revision': 8};
          return response(app);
        }
        if (o.method == 'POST') return response(app);
        app = {...app, 'state': 'revoked'};
        return response(null, status: 204);
      });
      await f.mount(t);
      expect(_find('openPlatform.notices.title'), findsNothing);
      await _tap(t, 'openPlatform.developers.editApp');
      await _fill(t, 'openPlatform.fields.name', 'Revised');
      await _tap(t, 'common.submit');
      final write = f.calls.singleWhere((o) => o.method == 'PATCH');
      expect(write.uri.path, '$_apps/demo');
      expect(write.data, containsPair('expected_revision', 7));
      expect(write.data, containsPair('name', 'Revised'));
      expect(write.data, isNot(contains('client_type')));
      expect(write.headers['Idempotency-Key'], isNotEmpty);
      await _tap(t, 'openPlatform.developers.rotateSecret');
      await _tap(t, 'common.confirm');
      expect(_find('openPlatform.developers.secretReplayHint'), findsOneWidget);
      expect(_find('openPlatform.developers.showSecret'), findsNothing);
      await _tap(t, 'common.close');
      await _tap(t, 'openPlatform.developers.revokeApp');
      await _tap(t, 'common.confirm');
      expect(_find('openPlatform.developers.rotateSecret'), findsNothing);
      expect(_find('openPlatform.developers.editApp'), findsNothing);
      expect(_find('openPlatform.webhooks.title'), findsNothing);
    },
  );

  testWidgets(
    'manage webhook, rotate, test, poll and page deliveries then delete',
    (t) async {
      var exists = false;
      var polls = 0;
      var hook = _hook;
      final f = _Platform((o) {
        final path = o.uri.path;
        if (path == _apps) {
          return response({
            'items': [_app],
          });
        }
        if (path == _hooks && o.method == 'GET') {
          return response([if (exists) hook]);
        }
        if (path == _hooks || path.endsWith('/rotate-secret')) {
          exists = true;
          return response({...hook, 'signing_secret': 'signing-test-value'});
        }
        if (path.endsWith('/test')) return response(_delivery);
        if (path.endsWith('/deliveries')) {
          polls++;
          if (o.uri.queryParameters['cursor'] == 'second') {
            return response({
              'items': [
                {
                  ..._delivery,
                  'id': 'previous',
                  'status': 'failed',
                  'error_code': 'timed_out',
                },
              ],
            });
          }
          return response({
            'items': [
              if (polls == 1)
                _delivery
              else
                {..._delivery, 'status': 'delivered', 'http_status': 204},
            ],
            'next_cursor': 'second',
          });
        }
        if (o.method == 'PATCH') {
          hook = {
            ...hook,
            ...Map<String, Object>.from(o.data as Map<String, dynamic>),
          }..remove('expected_revision');
          return response(hook);
        }
        if (o.method == 'DELETE') {
          exists = false;
          return response(null, status: 204);
        }
        throw TestFailure(o.uri.path);
      });
      await f.mount(t);
      await _tap(t, 'openPlatform.webhooks.title');
      await _tap(t, 'openPlatform.webhooks.add');
      await _fill(t, 'openPlatform.webhooks.url', _hook['url']! as String);
      await _tap(t, 'openPlatform.webhooks.add');
      await _tap(t, 'openPlatform.developers.showSecret');
      expect(find.text('signing-test-value'), findsOneWidget);
      await _tap(t, 'common.close');
      expect(
        find.text('signing-test-value', skipOffstage: false),
        findsNothing,
      );
      await _tap(t, 'openPlatform.webhooks.edit');
      await _fill(t, 'openPlatform.fields.description', 'New description');
      await _tap(t, 'openPlatform.webhookEvents.open_platform.app.approved');
      await _tap(t, 'common.save');
      final edit = f.calls.singleWhere((o) => o.method == 'PATCH');
      expect(edit.data, {
        'expected_revision': 5,
        'description': 'New description',
        'events': [
          'webhook.test',
          'oauth.grant.revoked',
          'open_platform.app.approved',
        ],
      });
      await _tap(t, 'openPlatform.webhooks.disable');
      expect(_find('openPlatform.webhooks.sendTest'), findsNothing);
      await _tap(t, 'openPlatform.webhooks.enable');
      await _tap(t, 'openPlatform.developers.rotateSecret');
      await _tap(t, 'common.confirm');
      await _tap(t, 'common.close');
      await _tap(t, 'openPlatform.webhooks.sendTest');
      expect(
        find.textContaining(_label('openPlatform.deliveryStates.pending')),
        findsOneWidget,
      );
      await t.pump(const Duration(seconds: 3));
      await t.pumpAndSettle();
      expect(
        find.textContaining(_label('openPlatform.deliveryStates.delivered')),
        findsOneWidget,
      );
      expect(
        f.calls.any(
          (o) =>
              o.uri.path.endsWith('/deliveries') &&
              o.uri.queryParameters['cursor'] == 'second',
        ),
        isTrue,
      );
      expect(find.textContaining('timed_out'), findsOneWidget);
      await _tap(t, 'common.back');
      await _tap(t, 'openPlatform.webhooks.delete');
      await _tap(t, 'common.confirm');
      expect(_find('openPlatform.webhooks.empty'), findsOneWidget);
      expect(
        f.calls.where((o) => o.method == 'DELETE').single.uri.path,
        '$_hooks/hook',
      );
      expect(
        f.calls
            .where((o) => ['POST', 'PATCH'].contains(o.method))
            .every((o) => o.headers['Idempotency-Key'] != null),
        isTrue,
      );
      final count = polls;
      await t.pump(const Duration(seconds: 30));
      expect(polls, count);
    },
  );

  testWidgets(
    'revoked public app keeps cleanup, valid notice transitions and trimmed notes',
    (t) async {
      var state = 'pending';
      Map<String, Object> notice() => {
        'id': 'notice',
        'app_id': 'demo',
        'user_ref': 'pairwise-subject',
        'scopes': ['catalog:read'],
        'reason': 'user_deleted',
        'acknowledgement': state,
        'ack_note': '',
        'created_at': _stamp,
      };
      final f = _Platform((o) {
        if (o.uri.path == _apps) {
          return response({
            'items': [
              {..._app, 'state': 'revoked', 'client_type': 'public'},
            ],
          });
        }
        if (o.method == 'POST') {
          state = o.data['acknowledgement'] as String;
          return response(notice());
        }
        return response({
          'items': [notice()],
        });
      });
      await f.mount(t);
      expect(_find('openPlatform.developers.rotateSecret'), findsNothing);
      await _tap(t, 'openPlatform.notices.title');
      expect(_find('openPlatform.notices.retention_exception'), findsNothing);
      await _fill(t, 'openPlatform.notices.note', '  read  ');
      await _tap(t, 'openPlatform.notices.received');
      final first = f.calls.singleWhere((o) => o.method == 'POST');
      expect(first.uri.path, '$_notices/notice/acknowledge');
      expect(first.data, {'acknowledgement': 'received', 'ack_note': 'read'});
      await _tap(t, 'openPlatform.notices.retention_exception');
      expect(_find('openPlatform.notices.received'), findsNothing);
      await _tap(t, 'openPlatform.notices.deleted');
      expect(_find('openPlatform.notices.note'), findsNothing);
      expect(state, 'deleted');
    },
  );

  testWidgets(
    'grant revocation retries the same subset and accepts a missing grant',
    (t) async {
      final deletes = <Uri>[];
      final f = _Platform((o) {
        if (o.method == 'DELETE') {
          deletes.add(o.uri);
          return response({}, status: deletes.length == 1 ? 503 : 404);
        }
        return response([
          if (deletes.length < 2)
            {
              'app_id': 'demo',
              'app_state': 'active',
              'grant_id': 'g1',
              'client_id': 'shc_example',
              'name': 'Campus Notes',
              'description': '',
              'homepage_url': '',
              'created_at': _stamp,
              'updated_at': _stamp,
              'scopes': ['catalog:read', 'profile:read'],
            },
        ]);
      });
      await f.mount(t, path: '/grants');
      await _tap(t, 'catalog:read');
      await _tap(t, 'openPlatform.authorizedApps.partial');
      f.session.http.changeSchool('west');
      await t.pumpAndSettle();
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(deletes, isEmpty);
      await _tap(t, 'common.confirm');
      await _tap(t, 'common.retryOriginal');
      expect(deletes, hasLength(2));
      expect(deletes.first, deletes.last);
      expect(deletes.first.queryParameters, {
        'grant_id': 'g1',
        'scopes': 'catalog:read',
      });
      expect(_find('openPlatform.authorizedApps.empty'), findsOneWidget);
    },
  );

  testWidgets(
    'the developer page opens a clean link input and only previews a matching StuHelper link',
    (t) async {
      final f = _Platform((o) {
        if (o.uri.path == _apps) return response({'items': <Object>[]});
        return response(_preview);
      });
      await f.mount(t);
      await _tap(t, 'openPlatform.authorize.title');
      final query = Uri(queryParameters: _query).query;
      for (final link in [
        'https://other.example.org/oauth/authorize?$query',
        'https://localhost/not-authorize?$query',
        'https://localhost/oauth/authorize?$query&client_id=second',
      ]) {
        await _fill(t, 'openPlatform.authorize.paste', link);
        await _tap(t, 'openPlatform.authorize.preview');
        expect(_find('openPlatform.authorize.invalidParams'), findsOneWidget);
        expect(f.calls, hasLength(1));
      }
      await _fill(
        t,
        'openPlatform.authorize.paste',
        'https://localhost/oauth/authorize?$query',
      );
      await _tap(t, 'openPlatform.authorize.preview');
      expect(f.calls.last.uri.queryParameters, _query);
      expect(_find('openPlatform.authorize.approve'), findsOneWidget);
      expect(find.byType(TextFormField), findsNothing);
      expect(f.browser.openedUris, isEmpty);
    },
  );

  testWidgets('a mismatched preview cannot show an approval button', (t) async {
    final f = _Platform(
      (o) => response({
        ..._preview,
        'requested_scopes': ['catalog:read', 'schedule:read'],
      }),
    );
    await f.mount(t, path: _location());
    expect(_find('openPlatform.authorize.invalidParams'), findsOneWidget);
    expect(_find('openPlatform.authorize.approve'), findsNothing);
    expect(f.calls, hasLength(1));
  });

  testWidgets(
    'access loss while deciding drops the result and clears the preview',
    (t) async {
      final pending = Completer<ResponseBody>();
      final f = _Platform(
        (o) => o.method == 'GET' ? response(_preview) : pending.future,
      );
      await f.mount(t, path: _location());
      final approve = _find('openPlatform.authorize.approve');
      await t.ensureVisible(approve);
      await t.tap(approve);
      await t.pump(const Duration(milliseconds: 100));
      expect(f.calls.last.method, 'POST');
      f.session.http.invalidateAuthorization();
      await t.pumpAndSettle();
      expect(f.calls.last.cancelToken?.isCancelled, isTrue);
      pending.complete(response({'redirect_to': _redirect()}));
      await t.pumpAndSettle();
      expect(f.browser.openedUris, isEmpty);
      expect(_find('openPlatform.authorize.approve'), findsNothing);
      expect(find.text('Campus Notes', skipOffstage: false), findsNothing);
    },
  );

  testWidgets(
    'public app cannot request client credentials, pending apps cannot send tests',
    (t) async {
      var created = false;
      final app = {
        ..._app,
        'client_type': 'public',
        'state': 'pending',
        'decision_reason': 'Under review',
      };
      final f = _Platform((o) {
        if (o.uri.path == _hooks) return response([_hook]);
        if (o.method == 'POST') {
          created = true;
          return response(app);
        }
        return response({
          'items': [if (created) app],
        });
      });
      await f.mount(t);
      await _tap(t, 'openPlatform.developers.createApp');
      await _fill(t, 'openPlatform.fields.name', 'Campus Notes');
      await _tap(t, 'openPlatform.grantTypes.client_credentials');
      await _tap(t, 'openPlatform.clientTypes.public');
      final option = t.widget<CheckboxListTile>(
        find.widgetWithText(
          CheckboxListTile,
          _label('openPlatform.grantTypes.client_credentials'),
        ),
      );
      expect(option.value, isFalse);
      expect(option.onChanged, isNull);
      await _fill(
        t,
        'openPlatform.fields.redirectUris',
        'http://127.0.0.2:1234/cb',
      );
      await _tap(t, 'openPlatform.developers.createApp');
      final body = f.calls.singleWhere((r) => r.method == 'POST').data;
      expect(body, containsPair('client_type', 'public'));
      expect(
        body,
        containsPair('grant_types', ['authorization_code', 'refresh_token']),
      );
      expect(_find('openPlatform.developers.showSecret'), findsNothing);
      expect(_find('openPlatform.developers.rotateSecret'), findsNothing);
      expect(find.textContaining('Under review'), findsOneWidget);
      await _tap(t, 'openPlatform.webhooks.title');
      expect(_find('openPlatform.webhooks.sendTest'), findsNothing);
      expect(_find('openPlatform.webhooks.deliveries'), findsOneWidget);
    },
  );

  testWidgets(
    'revision conflict reloads from server and does not retry stale edits',
    (t) async {
      var revision = 7;
      final f = _Platform((o) {
        if (o.method == 'PATCH') {
          revision++;
          return response({'code': 'conflict'}, status: 409);
        }
        return response({
          'items': [
            {..._app, 'name': 'Revision $revision', 'revision': revision},
          ],
        });
      });
      await f.mount(t);
      await _tap(t, 'openPlatform.developers.editApp');
      await _tap(t, 'common.submit');
      expect(find.text('Revision 8'), findsOneWidget);
      expect(_find('common.retryOriginal'), findsNothing);
      expect(f.calls.where((o) => o.method == 'PATCH'), hasLength(1));
    },
  );

  testWidgets(
    'late rotation from the previous session cannot reopen the credential',
    (t) async {
      final pending = Completer<ResponseBody>();
      final f = _Platform(
        (o) => o.method == 'POST'
            ? pending.future
            : response({
                'items': [_app],
              }),
      );
      await f.mount(t);
      await _tap(t, 'openPlatform.developers.rotateSecret');
      final confirm = _find('common.confirm');
      final position = t.getCenter(confirm);
      await t.tap(confirm);
      // The first tap closes the dialog. Repeat at the same physical point.
      expect(confirm.hitTestable(), findsNothing);
      await t.tapAt(position);
      await t.pump(const Duration(milliseconds: 100));
      expect(f.calls.where((o) => o.method == 'POST'), hasLength(1));
      f.session.http.clear();
      await t.pumpAndSettle();
      pending.complete(
        response({..._app, 'client_secret': 'synthetic-test-value'}),
      );
      await t.pumpAndSettle();
      expect(_find('openPlatform.developers.showSecret'), findsNothing);
      expect(
        find.text('synthetic-test-value', skipOffstage: false),
        findsNothing,
      );
    },
  );

  testWidgets(
    'a preview error can be retried and loopback callbacks use only the confirmed endpoint',
    (t) async {
      const target = 'http://[::1]:8888/cb';
      final query = {..._query, 'redirect_uri': target};
      var attempts = 0;
      final callback = Uri.parse(target).replace(
        queryParameters: {'code': 'test-code', 'state': _query['state']!},
      );
      final f = _Platform((o) {
        if (o.method == 'POST') {
          return response({'redirect_to': callback.toString()});
        }
        if (++attempts == 1) return response({}, status: 503);
        return response({..._preview, 'redirect_uri': target});
      });
      await f.mount(t, path: _location(query));
      expect(_find('openPlatform.authorize.approve'), findsNothing);
      await _tap(t, 'common.retry');
      expect(attempts, 2);
      expect(f.browser.openedUris, isEmpty);
      await _tap(t, 'openPlatform.authorize.approve');
      expect(f.browser.openedUris.single, callback);
    },
  );

  testWidgets(
    'full revocation requires confirmation and omits the scopes parameter',
    (t) async {
      final deletes = <Uri>[];
      final f = _Platform((o) {
        if (o.method == 'DELETE') {
          deletes.add(o.uri);
          return response(null, status: 204);
        }
        return response([
          if (deletes.isEmpty)
            {
              'app_id': 'demo',
              'app_state': 'active',
              'grant_id': 'g2',
              'client_id': 'shc_example',
              'name': 'Campus Notes',
              'description': '',
              'homepage_url': '',
              'created_at': _stamp,
              'updated_at': _stamp,
              'scopes': ['catalog:read'],
            },
        ]);
      });
      await f.mount(t, path: '/grants');
      expect(_find('openPlatform.authorizedApps.partial'), findsNothing);
      await _tap(t, 'openPlatform.authorizedApps.revoke');
      await _tap(t, 'common.cancel');
      expect(deletes, isEmpty);
      await _tap(t, 'openPlatform.authorizedApps.revoke');
      await _tap(t, 'common.confirm');
      expect(deletes.single.queryParameters, {'grant_id': 'g2'});
      expect(_find('openPlatform.authorizedApps.empty'), findsOneWidget);
    },
  );

  testWidgets(
    'polling stops after ten attempts and manual refresh stays available',
    (t) async {
      var count = 0;
      final f = _Platform((o) {
        if (o.uri.path == _apps) {
          return response({
            'items': [_app],
          });
        }
        if (o.uri.path == _hooks) return response([_hook]);
        count++;
        return response({
          'items': [
            {..._delivery, 'status': 'retrying'},
          ],
        });
      });
      await f.mount(t);
      await _tap(t, 'openPlatform.webhooks.title');
      await _tap(t, 'openPlatform.webhooks.deliveries');
      for (var i = 0; i < 12; i++) {
        await t.pump(const Duration(seconds: 3));
        await t.pumpAndSettle();
      }
      expect(count, 11);
      await _tap(t, 'common.refresh');
      expect(count, 12);
    },
  );

  testWidgets(
    'native router requires login without retaining OAuth query values',
    (t) async {
      final f = MobileFixture(guest: true);
      await f.mount(t);
      f.router(t).go(_location());
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.path, '/auth');
      expect(f.session.pendingIntent?.params, isEmpty);
      expect(f.calls.where((o) => o.uri.path.startsWith(_auth)), isEmpty);
    },
  );

  testWidgets(
    'registered developer route exposes authorization on a narrow RTL device',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 720);
      addTearDown(() {
        t.view.resetDevicePixelRatio();
        t.view.resetPhysicalSize();
      });
      const ar = Locale('ar', 'EG');
      final labels = dictionaries[ar]!;
      final f = MobileFixture();
      await f.mount(t, locale: ar, mode: ThemeMode.dark);
      f.router(t).go('/developerApps');
      await t.pumpAndSettle();
      expect(
        find.text(labels['openPlatform.developers.empty']!),
        findsOneWidget,
      );
      final entry = find.text(labels['openPlatform.authorize.title']!);
      expect(Directionality.of(t.element(entry)), TextDirection.rtl);
      await t.ensureVisible(entry);
      await t.tap(entry);
      await t.pumpAndSettle();
      expect(f.router(t).state.uri.path, '/oauthAuthorize');
      expect(
        find.text(labels['openPlatform.authorize.paste']!),
        findsOneWidget,
      );
      expect(f.calls.where((o) => o.uri.path.startsWith(_auth)), isEmpty);
    },
  );

  testWidgets(
    'acknowledgment refresh preserves other notice drafts until the pane closes',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(480, 1600);
      addTearDown(() {
        t.view.resetDevicePixelRatio();
        t.view.resetPhysicalSize();
      });
      var received = false;
      Map<String, Object> notice(String id) => {
        'id': id,
        'app_id': 'demo',
        'user_ref': 'pairwise-$id',
        'scopes': ['catalog:read'],
        'reason': 'user_deleted',
        'acknowledgement': id == 'first' && received ? 'received' : 'pending',
        'ack_note': '',
        'created_at': _stamp,
      };
      final f = _Platform((o) {
        if (o.uri.path == _apps) {
          return response({
            'items': [
              {..._app, 'client_type': 'public'},
            ],
          });
        }
        if (o.method == 'POST') {
          received = true;
          return response(notice('first'));
        }
        return response({
          'items': [notice('first'), notice('second')],
        });
      });
      await f.mount(t);
      await _tap(t, 'openPlatform.notices.title');
      final fields = find.byType(TextFormField);
      await t.enterText(fields.last, 'Other note');
      await t.tap(_find('openPlatform.notices.received').first);
      await t.pumpAndSettle();
      expect(received, isTrue);
      expect(find.text('Other note'), findsOneWidget);
      await _tap(t, 'common.back');
      await _tap(t, 'openPlatform.notices.title');
      expect(find.text('Other note'), findsNothing);
    },
  );

  testWidgets(
    'negotiated token refresh preserves one explicit decision and returns the validated callback once',
    (t) async {
      final refresh = Completer<ResponseBody>();
      var submissions = 0;
      final f = _Platform((o) {
        if (o.uri.path == '/api/v1/auth/tokens/refresh') return refresh.future;
        if (o.method == 'GET') return response(_preview);
        if (++submissions == 1) return response({}, status: 401);
        return response({'redirect_to': _redirect()});
      });
      await f.mount(t, path: _location());
      await f.session.vault.write('synthetic-refresh');
      final approve = _find('openPlatform.authorize.approve');
      await t.ensureVisible(approve);
      await t.tap(approve);
      await t.pump(const Duration(milliseconds: 100));
      await t.pump(const Duration(milliseconds: 100));
      expect(f.calls.last.uri.path, '/api/v1/auth/tokens/refresh');
      expect(f.browser.openedUris, isEmpty);
      refresh.complete(response(tokens('next')));
      await t.pumpAndSettle();
      expect(submissions, 2);
      expect(f.browser.openedUris, [Uri.parse(_redirect())]);
      expect(f.calls.last.data, f.calls[1].data);
    },
  );
}
