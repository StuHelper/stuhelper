import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart' show ProviderContainer;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart'
    show AppRouteMeta, RouteSchoolSource;
import 'package:stuhelper_native/features/account/account.dart' show profile;
import 'package:stuhelper_native/platform/file_bridge.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'fixture.dart';
import 'legal_reading_test.dart' show attempt, document, slug, tr;
import 'mobile_fixture.dart';
import 'transport.dart';

class _Picker implements FilePickerPort {
  @override
  Future<PickedFile?> pick({bool image = false}) async {
    expect(image, isTrue);
    return (name: 'test.png', size: 3, bytes: Stream.value(Uint8List(3)));
  }
}

class _Account extends MobileFixture {
  _Account({super.guest, super.closing});

  final patches = <Object?>[];
  int revision = 1;
  int extraDevices = 0;
  bool failPrivacy = false;
  bool cacheable = false;
  bool denyAvatar = false;
  bool shown = true;

  @override
  ResponseBody handle(RequestOptions o) {
    final path = o.uri.path;
    ResponseBody reply(Object? data, {int status = 200}) {
      calls.add(o);
      return response(data, status: status, cache: 'no-store');
    }

    if (path.endsWith('/media/uploads')) {
      return reply({
        'id': 'upload',
        'state': 'complete',
        'asset_id': sampleId,
        'declared_size': 3,
        'uploaded_bytes': 3,
        'filename': 'test.png',
      });
    }
    if (path.endsWith('/users/synthetic')) {
      return reply({
        'username': 'synthetic',
        'display_name': 'Public name',
        'avatar_url': '/api/v1/users/synthetic/avatar',
        'bio': 'Public bio',
        'preferred_school': 'east',
        'show_department': true,
        'department': 'Design',
        'show_badge': false,
        'badge': 'Hidden badge',
        'show_grade': false,
        'show_resources': true,
        'show_reviews': true,
      });
    }
    if (path.endsWith('/avatar')) {
      final denied = denyAvatar;
      denyAvatar = false;
      return reply({}, status: denied ? 403 : 404);
    }
    if (path.endsWith('/profile/me')) {
      if (o.method == 'PATCH') {
        patches.add(o.data);
        if (failPrivacy) return reply({'code': 'invalid'}, status: 422);
        revision++;
        if (o.data['privacy_settings'] != null) shown = false;
      }
      return reply({
        'username': 'synthetic',
        'display_name': 'Alex Lin',
        'avatar_url': revision < 3 ? '/api/v1/users/synthetic/avatar' : '',
        if (revision < 3) 'avatar_asset_id': sampleId,
        'avatar_review_state': '',
        'display_name_review_state': 'pending',
        'pending_display_name': 'Queued name',
        'profile_revision': revision,
        'bio': 'Saved bio',
        'preferred_school': 'east',
        'preferred_locale': 'fr-FR',
        'username_changed_at': null,
        'closure_effective_at': null,
        'privacy_settings': {
          for (final key in [
            'avatar',
            'school',
            'department',
            'grade',
            'reviews',
            'resources',
            'badge',
          ])
            'show_$key': true,
          'show_bio': shown,
        },
        'group_card_consent': {
          for (final key in [
            'name',
            'gender',
            'department',
            'grade',
            'nickname',
            'school',
            'student_id',
          ])
            key: false,
        },
      });
    }
    if (path.endsWith('/auth/sessions')) {
      return reply([
        {
          'id': sampleId,
          'auth_kind': 'bearer',
          'client_kind': 'native',
          'current': true,
          'device_label': 'Synthetic phone',
          'created_at': sampleTime,
          'expires_at': '2027-12-12T00:00:00Z',
        },
        for (var i = 1; i <= extraDevices; i++)
          {
            'id': 'device-$i',
            'auth_kind': 'bearer',
            'client_kind': 'native',
            'current': false,
            'device_label': 'Mobile $i',
            'created_at': sampleTime,
            'expires_at': '2027-12-12T00:00:00Z',
          },
      ]);
    }
    if (path.endsWith('/profile/closure') && o.method == 'GET') {
      return reply({'status': 'none', 'cooling_days': 14});
    }
    if (path.endsWith('/bind-code')) {
      if (cacheable) return response({'bind_code': 'UNSAFE', 'expires_in': 60});
      return reply({'bind_code': 'SYNTHETIC', 'expires_in': 3});
    }
    if (path.endsWith('/versions')) {
      return reply([
        for (final i in [2, 1])
          {
            'version': 'v$i',
            'digest': '$i' * 64,
            'status': i == 1 ? 'archived' : 'published',
            'require_reread': false,
            'effective_date': '2026-12-01',
          },
      ]);
    }
    if (path.endsWith('/versions/v1')) {
      return reply({...document(), 'status': 'archived'});
    }
    if (path.endsWith('/versions/v2') || path.endsWith('/documents/$slug')) {
      return reply(document(version: 2));
    }
    if (path.endsWith('/reading/$slug/start')) {
      return reply(attempt(DateTime.utc(2020), version: 2));
    }
    if (path.endsWith('/reading/$slug')) {
      return reply(attempt(DateTime.utc(2020), version: 2, confirmed: true));
    }
    return super.handle(o);
  }

  Future<GoRouter> visit(WidgetTester t, String path) async {
    await mount(t);
    final r = router(t);
    r.go(path);
    await t.pumpAndSettle();
    return r;
  }
}

Future<void> _tap(WidgetTester t, String text) async {
  final finder = find.text(text).first;
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  await t.tap(finder);
  await t.pumpAndSettle();
}

void main() {
  testWidgets(
    'E09-002 E09-004 H03-002 H03-003 profile retains edited fields after a covered route and guards toolbar back',
    (t) async {
      t.view.physicalSize = const Size(600, 2100);
      t.view.devicePixelRatio = 1;
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      final f = _Account();
      await f.mount(t);
      unawaited(f.router(t).push<void>('/profile'));
      await t.pumpAndSettle();
      expect(find.text('@synthetic'), findsOneWidget);
      expect(find.text(tr('auth.username')), findsNothing);
      await t.enterText(find.byType(TextFormField).first, 'Draft Name');
      await t.enterText(find.byType(TextFormField).at(2), 'Draft bio');
      await Scrollable.ensureVisible(
        t.element(find.text('@synthetic')),
        alignment: .5,
      );
      await t.pumpAndSettle();
      await t.tap(find.text('@synthetic'));
      await t.pumpAndSettle();
      expect(find.text('Public name'), findsOneWidget);
      await t.tap(find.byTooltip('Back'));
      await t.pumpAndSettle();
      expect(find.text('Draft Name'), findsOneWidget);
      expect(find.text('Draft bio'), findsOneWidget);
      await t.tap(find.byTooltip('Back'));
      await t.pumpAndSettle();
      expect(find.text(tr('common.leaveUnsaved')), findsOneWidget);
      await _tap(t, tr('common.cancel'));
      expect(find.text('Draft bio'), findsOneWidget);
      expect(f.patches, isEmpty);
    },
  );
  testWidgets(
    'E09-003 avatar result waits for the same profile after OS pause',
    (t) async {
      final picker = PendingPicker();
      final f = _Account()
        ..picker = picker
        ..capabilities.add('media');
      await f.visit(t, '/profile');
      await t.enterText(find.byType(TextFormField).at(2), 'Keep my bio');
      final avatar = find.text(tr('profile.uploadAvatar'));
      await Scrollable.ensureVisible(t.element(avatar), alignment: .5);
      await t.pumpAndSettle();
      await t.tap(avatar);
      await t.pump();
      expect(picker.requestedImage, isTrue);
      final s = f.session;
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pump();
      picker.result.complete((
        name: 'test.png',
        size: 3,
        bytes: Stream.value(Uint8List(3)),
      ));
      await t.pump();
      expect(f.patches, isEmpty);
      s.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      expect(f.patches.single, {
        'expected_revision': 1,
        'avatar_asset_id': sampleId,
      });
      expect(find.text('Keep my bio'), findsOneWidget);
    },
  );

  testWidgets('devices expands a bounded page without reloading session rows', (
    t,
  ) async {
    final f = _Account()..extraDevices = 24;
    await f.visit(t, '/devices');
    expect(find.textContaining('Mobile 24'), findsNothing);
    await _tap(t, tr('common.loadMore'));
    expect(find.textContaining('Mobile 24'), findsOneWidget);
    expect(
      f.calls.where((r) => r.uri.path.endsWith('/auth/sessions')),
      hasLength(1),
    );
  });

  testWidgets(
    'a denied public avatar falls back without replaying the refused read',
    (t) async {
      final f = _Account(guest: true)..denyAvatar = true;
      await f.visit(t, '/publicProfile?username=synthetic');
      expect(
        f.calls.where((r) => r.uri.path.endsWith('/avatar')),
        hasLength(1),
      );
      expect(find.text('P'), findsOneWidget);
    },
  );

  testWidgets(
    'a non-void account scope preserves protected content across schools',
    (t) async {
      final f = _Account();
      await f.mount(
        t,
        extensions: [
          StuHelperNativeExtension(
            id: 'account-scope',
            routes: {
              'typedAccount': AppRouteMeta(
                titleKey: 'security.title',
                view: (_) => const ScopedRouteContent<String>(
                  'typedAccount',
                  ProtectedContentScope(child: Text('Account content')),
                  sliver: false,
                ),
              ),
            },
          ),
        ],
      );
      f.router(t).go('/typedAccount');
      await t.pumpAndSettle();
      expect(find.text('Account content'), findsOneWidget);
      f.session.http.changeSchool('west');
      await t.pumpAndSettle();
      expect(find.text('Account content'), findsOneWidget);
      f.session.http.invalidateAuthorization();
      await t.pumpAndSettle();
      expect(find.text('Account content'), findsNothing);
      expect(find.text(tr('common.retry')), findsOneWidget);
    },
  );

  testWidgets(
    'school resolution keeps the active legal document and reading attempt',
    (t) async {
      final f = _Account();
      await f.visit(t, '/legalReading?slug=$slug');
      expect(find.text('Document 2'), findsOneWidget);
      f.session.http.changeSchool('west');
      await t.pumpAndSettle();
      expect(find.text('Document 2'), findsOneWidget);
      expect(find.text(tr('legal.readingGate.confirm')), findsOneWidget);
      expect(f.calls.where((o) => o.path.endsWith('/start')), hasLength(1));
      f.session.http.invalidateAuthorization();
      await t.pumpAndSettle();
      expect(find.text('Document 2'), findsNothing);
    },
  );

  testWidgets(
    'voluntary guide reads check status before starting a new attempt',
    (t) async {
      final f = _Account();
      await f.visit(t, '/legalReading?slug=$slug&tab=status');
      expect(find.text(tr('legal.readingGate.confirmed')), findsOneWidget);
      expect(f.calls.where((r) => r.uri.path.endsWith('/start')), isEmpty);
    },
  );

  testWidgets(
    'avatar upload uses the account scope, then saves only the asset receipt',
    (t) async {
      final f = _Account();
      final browser = TestBrowser();
      final container = ProviderContainer(
        overrides: [
          sessionProvider.overrideWith(
            () => SessionController(
              adapter: Transport(f.handle),
              picker: _Picker(),
              schoolStore: f.store,
              vault: f.vault,
              browser: browser,
              receiver: browser,
            ),
          ),
        ],
      );
      addTearDown(container.dispose);
      final s = container.read(sessionProvider.notifier);
      s.http.access = 'sample';
      await t.runAsync(s.recheck);
      s.http.changeSchool('east');
      s.capabilities = ['media'];
      final router = GoRouter(
        routes: [
          GoRoute(
            path: '/',
            builder: (c, _) =>
                Scaffold(body: SingleChildScrollView(child: profile(c))),
          ),
        ],
      );
      addTearDown(router.dispose);
      await t.pumpWidget(
        AppScope(
          session: s,
          child: MaterialApp.router(
            routerConfig: router,
            locale: const Locale('en', 'US'),
            supportedLocales: dictionaries.keys,
            localizationsDelegates: const [
              StuHelperLocalizationsDelegate(),
              ...GlobalMaterialLocalizations.delegates,
            ],
          ),
        ),
      );
      await t.pumpAndSettle();
      await _tap(t, tr('profile.uploadAvatar'));
      final created = f.calls.singleWhere(
        (r) => r.uri.path.endsWith('/media/uploads'),
      );
      expect(created.uri.queryParameters.containsKey('school'), isFalse);
      expect(created.data, containsPair('purpose', 'profile_avatar'));
      expect(f.patches, [
        {'expected_revision': 1, 'avatar_asset_id': sampleId},
      ]);
    },
  );

  testWidgets(
    'pinned legal documents retain dotted versions and reject mismatched digests',
    (t) async {
      final f = _Account();
      final digest = 'a' * 64;
      final router = await f.visit(
        t,
        '/legalReading?slug=$slug&version=v1&digest=$digest',
      );
      expect(find.text(tr('error.invalid')), findsOneWidget);
      expect(find.text('Document 1'), findsNothing);
      router.go('/legalReading?slug=$slug&version=v1&digest=bad');
      await t.pumpAndSettle();
      expect(find.text(tr('error.invalid')), findsOneWidget);
      expect(
        f.calls.where((o) => o.path.endsWith('/versions/v1')),
        hasLength(1),
      );
      f.session.remember('legalReading', {
        'slug': slug,
        'version': 'v1.2',
        'digest': digest,
      }, scoped: false);
      expect(f.session.pendingIntent?.params, {
        'slug': slug,
        'version': 'v1.2',
        'digest': digest,
      });
      f.session.remember('legalReading', {
        'slug': slug,
        'version': '../bad',
        'digest': 'invalid',
      }, scoped: false);
      expect(f.session.pendingIntent?.params, {'slug': slug});
    },
  );

  testWidgets('direct version links are read-only and reject malformed input', (
    t,
  ) async {
    final f = _Account();
    final router = await f.visit(t, '/legalReading?slug=$slug&version=v1');
    expect(find.text('Document 1'), findsOneWidget);
    expect(find.text(tr('legal.status.archived')), findsOneWidget);
    router.go('/legalReading?slug=$slug&version=..%2Fbad');
    await t.pumpAndSettle();
    expect(find.text(tr('error.invalid')), findsOneWidget);
    expect(f.calls.where((r) => r.uri.path.contains('/legal/')), hasLength(1));
    expect(f.calls.last.uri.path, endsWith('/versions/v1'));
  });

  testWidgets('media capability controls access to the system avatar picker', (
    t,
  ) async {
    final f = _Account();
    await f.visit(t, '/profile');
    expect(find.text(tr('profile.uploadAvatar')), findsNothing);
    expect(find.text(tr('profile.clearAvatar')), findsOneWidget);
  });

  testWidgets('ignores a binding code that lacks a no-store receipt', (
    t,
  ) async {
    final f = _Account()
      ..capabilities.add('auth.wechat_mp')
      ..cacheable = true;
    await f.visit(t, '/devices');
    await _tap(t, tr('devices.bind'));
    expect(find.text('UNSAFE'), findsNothing);
  });

  testWidgets(
    'a guest sees only visible public fields and the hosted avatar fallback',
    (t) async {
      final f = _Account(guest: true);
      await f.visit(t, '/publicProfile?username=synthetic');
      expect(find.text('Public name'), findsOneWidget);
      expect(find.text('Public bio'), findsOneWidget);
      expect(find.textContaining('Design'), findsOneWidget);
      expect(find.textContaining('Hidden badge'), findsNothing);
      expect(find.text('P'), findsOneWidget);
      expect(
        f.calls.where((r) => r.uri.path.endsWith('/users/synthetic/avatar')),
        hasLength(1),
      );
      expect(f.calls.where((r) => r.uri.path.endsWith('/profile/me')), isEmpty);
    },
  );

  testWidgets('the Me handle opens the saved public profile', (t) async {
    final f = _Account();
    final r = await f.visit(t, '/me');
    await _tap(t, '@synthetic');
    expect(r.state.uri.pathSegments.last, 'publicProfile');
    expect(r.state.uri.queryParameters['username'], 'synthetic');
    expect(find.text('Public bio'), findsOneWidget);
  });

  testWidgets('a malformed public handle cannot start a read', (t) async {
    final f = _Account(guest: true);
    await f.visit(t, '/publicProfile?username=..%2Fme');
    expect(find.text(tr('error.invalid')), findsOneWidget);
    expect(f.calls.where((r) => r.uri.path.contains('/users/')), isEmpty);
  });

  testWidgets(
    'privacy and hosted avatar changes are isolated from unsaved fields',
    (t) async {
      final f = _Account()..capabilities.addAll(['media', 'ee.qq_groups']);
      await f.visit(t, '/profile');
      expect(find.text('Queued name'), findsOneWidget);
      expect(find.text(tr('profile.uploadAvatar')), findsOneWidget);
      expect(find.text('Français'), findsOneWidget);
      await t.enterText(find.byType(TextFormField).at(2), 'My draft');
      await t.pumpAndSettle();
      await _tap(t, tr('profile.show_bio'));
      await _tap(t, tr('profile.clearAvatar'));
      expect(f.patches, [
        {
          'expected_revision': 1,
          'privacy_settings': {'show_bio': false},
        },
        {'expected_revision': 2, 'clear_avatar': true},
      ]);
      expect(find.text('My draft'), findsOneWidget);
      f.failPrivacy = true;
      await _tap(t, tr('privacy.groupCard.name'));
      expect(f.patches.last, {
        'expected_revision': 3,
        'group_card_consent': {'name': true},
      });
      expect(
        t
            .widget<SwitchListTile>(
              find.widgetWithText(SwitchListTile, tr('privacy.groupCard.name')),
            )
            .value,
        isFalse,
      );
      f.failPrivacy = false;
      await _tap(t, tr('profile.save'));
      expect(f.patches.last, {'expected_revision': 3, 'bio': 'My draft'});
    },
  );

  testWidgets(
    'device code expires and clears on background and covered routes',
    (t) async {
      final f = _Account()..capabilities.add('auth.wechat_mp');
      final r = await f.visit(t, '/devices');
      expect(find.text(tr('devices.others')), findsNothing);
      await _tap(t, tr('devices.bind'));
      expect(find.text('SYNTHETIC'), findsOneWidget);
      f.session.http.changeSchool('west');
      await t.pump();
      expect(find.text('SYNTHETIC'), findsOneWidget);
      expect(f.calls.where((o) => o.path.endsWith('/bind-code')), hasLength(1));
      await t.pump(const Duration(seconds: 3));
      expect(find.text('SYNTHETIC'), findsNothing);
      await _tap(t, tr('devices.bind'));
      f.session.foreground.value = false;
      await t.pump();
      expect(find.text('SYNTHETIC', skipOffstage: false), findsNothing);
      f.session.foreground.value = true;
      await t.pumpAndSettle();
      await _tap(t, tr('devices.bind'));
      unawaited(r.push<void>('/settings'));
      await t.pumpAndSettle();
      expect(find.text('SYNTHETIC', skipOffstage: false), findsNothing);
      r.pop();
      await t.pumpAndSettle();
      expect(find.text('SYNTHETIC'), findsNothing);
    },
  );
  for (final closing in [true, false]) {
    testWidgets('cannot bind while closing or disabled ($closing)', (t) async {
      final f = _Account(closing: closing);
      if (closing) f.capabilities.add('auth.wechat_mp');
      await f.visit(t, '/devices');
      expect(find.text(tr('devices.bind')), findsNothing);
      expect(f.calls.where((r) => r.uri.path.endsWith('/bind-code')), isEmpty);
    });
  }

  testWidgets(
    'a member can inspect both pinned versions without starting or confirming',
    (t) async {
      final f = _Account();
      await f.visit(t, '/legalReading?slug=$slug&tab=history');
      for (final i in [1, 2]) {
        await _tap(t, 'v$i');
        expect(find.text('Document $i'), findsOneWidget);
        expect(find.text(tr('legal.readingGate.confirm')), findsNothing);
        expect(f.calls.last.uri.queryParameters['locale'], 'en-US');
        await _tap(t, tr('legal.viewVersions'));
      }
      expect(f.calls.where((r) => r.uri.path.contains('/reading/')), isEmpty);
      await _tap(t, tr('legal.backToCurrent'));
      expect(find.text(tr('legal.readingGate.confirmed')), findsOneWidget);
      expect(f.calls.last.uri.path, endsWith('/reading/$slug'));
      expect(f.calls.where((r) => r.uri.path.endsWith('/start')), isEmpty);
    },
  );

  testWidgets('guest history and current guide never invoke member endpoints', (
    t,
  ) async {
    final f = _Account(guest: true);
    await f.visit(t, '/legalReading?slug=$slug');
    await _tap(t, tr('legal.viewVersions'));
    await _tap(t, 'v1');
    expect(find.text(tr('legal.status.archived')), findsOneWidget);
    expect(f.calls.where((r) => r.uri.path.contains('/reading/')), isEmpty);
  });

  testWidgets(
    'pending consent opens an active school without changing the global preference',
    (t) async {
      final f = _Account()..consent = true;
      f.school = null;
      await f.mount(
        t,
        extensions: [
          StuHelperNativeExtension(
            id: 'test',
            routes: {
              'docs': AppRouteMeta(
                titleKey: 'legal.title',
                consentExempt: true,
                schoolSource: RouteSchoolSource.resource,
                currentWhenUntargeted: true,
                view: (c) => Text('Reading ${c.school}'),
              ),
            },
            entries: const [
              NativeSlotEntry(
                slot: MobileSlot.homeServices,
                route: 'docs',
                icon: MobileIcon.book,
                order: 1,
                params: {'tab': 'history'},
              ),
            ],
          ),
        ],
      );
      expect(f.session.http.school, isEmpty);
      await _tap(t, tr('legal.title'));
      await _tap(t, 'WEST University');
      expect(find.text('Reading west'), findsOneWidget);
      expect(f.router(t).state.uri.queryParameters, {
        'tab': 'history',
        'school': 'west',
      });
      expect(f.session.http.school, isEmpty);
      expect(f.store.values, isEmpty);
      expect(f.calls.where((r) => r.uri.path.endsWith('/profile/me')), isEmpty);
    },
  );

  testWidgets('pending consent only exposes enabled and exempt home services', (
    t,
  ) async {
    final f = _Account()..consent = true;
    await f.mount(
      t,
      extensions: [
        StuHelperNativeExtension(
          id: 'example',
          routes: {
            for (final key in ['exempt', 'restricted', 'disabled'])
              key: AppRouteMeta(
                titleKey: key,
                consentExempt: key != 'restricted',
                capability: key == 'disabled' ? 'absent' : null,
                view: (_) => Text('Opened $key'),
              ),
          },
          entries: [
            for (final key in ['exempt', 'restricted', 'disabled'])
              NativeSlotEntry(
                slot: MobileSlot.homeServices,
                route: key,
                icon: MobileIcon.book,
                order: 1,
              ),
          ],
        ),
      ],
    );
    expect(find.text('exempt'), findsOneWidget);
    expect(find.text('restricted'), findsNothing);
    expect(find.text('disabled'), findsNothing);
    await _tap(t, 'exempt');
    expect(find.text('Opened exempt'), findsOneWidget);
  });
  testWidgets(
    'H-22 hides group card consent switches without ee.qq_groups and H-47 shows server cooling_days',
    (t) async {
      final f = _Account();
      await f.visit(t, '/profile');
      expect(find.text(tr('privacy.groupCard.name')), findsNothing);
      await _tap(t, tr('security.closure.request'));
      expect(find.textContaining('14'), findsWidgets);
    },
  );
  testWidgets(
    'the account notification section focuses security and closure controls',
    (t) async {
      final f = _Account();
      await f.visit(t, '/profile?section=account');
      expect(find.text(tr('devices.title')), findsOneWidget);
      expect(find.text(tr('security.closure.request')), findsOneWidget);
      expect(find.text(tr('profile.uploadAvatar')), findsNothing);
    },
  );
}
