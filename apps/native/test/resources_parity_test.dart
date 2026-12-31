import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_riverpod/flutter_riverpod.dart' show ProviderContainer;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart' show AppRouteMeta;
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/resources/resources.dart';

import 'package:stuhelper_native/platform/file_bridge.dart';

import 'fixture.dart';
import 'journeys_test.dart' as journeys show mount;
import 'mobile_fixture.dart';
import 'transport.dart';

String text(String key) => dictionaries[const Locale('en', 'US')]![key]!;
final file = {
  'id': 'f',
  'media_asset_id': 'asset',
  'display_name': 'notes.txt',
  'size_bytes': 5,
  'mime_type': 'text/plain',
  'sha256': 'a' * 64,
};
final resource = {
  'id': 'r',
  'short_code': '1000000001',
  'school': 'east',
  'campus': 'main',
  'course_id': 'course-0',
  'course_name': 'Math',
  'teacher_id': 't',
  'term_id': 'term',
  'directory_id': 'leaf',
  'uploader': null,
  'mine': true,
  'state': 'published',
  'access': 'public',
  'revision': 7,
  'version': {
    'id': 'v',
    'version_no': 2,
    'state': 'published',
    'title': 'Notes',
    'category_id': 'cat',
    'attributes': {'year': 2025},
    'access': 'restricted',
    'origin_kind': 'unknown',
    'tags': ['A'],
    'files': [file],
  },
};

class _Picker implements FilePickerPort {
  @override
  Future<PickedFile?> pick({bool image = false}) async =>
      (name: 'new.txt', size: 5, bytes: Stream.value(Uint8List(5)));
}

class _Fixture extends MobileFixture {
  bool draftOnly = false;
  bool locked = false, enabled = true, failed = false, pending = false;
  final writes = <Map<String, Object?>>[];
  final submissions = <String>[];
  @override
  ResponseBody handle(RequestOptions o) {
    final path = o.uri.path;
    ResponseBody ok(Object body, {int status = 200}) {
      calls.add(o);
      return response(body, status: status, cache: 'no-store');
    }

    if (path.endsWith('/media/uploads')) {
      return ok({
        'id': 'upload',
        'filename': 'new.txt',
        'declared_size': 5,
        'uploaded_bytes': 5,
        'state': 'ready',
        'asset_id': 'new-asset',
        'sha256': 'a' * 64,
      });
    }
    if (path.endsWith('/duplicates')) {
      return ok([
        {...resource, 'short_code': '1000000002'},
      ]);
    }
    if (path.endsWith('/resources/meta')) {
      return ok({
        'max_bytes': 1024,
        'max_files': 3,
        'upload_enabled': enabled,
        'categories': [
          {
            'id': 'cat',
            'status': 'active',
            'names': {'en-US': 'Study'},
            'group_by_field': 'year',
            'fields_schema': [
              {
                'key': 'year',
                'names': {'en-US': 'Year'},
                'type': 'integer',
                'filterable': true,
              },
            ],
          },
        ],
      });
    }
    if (path.endsWith('/directories')) {
      return ok([
        {
          'id': 'leaf',
          'parent_id': 'root',
          'names': {'en-US': 'Lectures'},
          'status': 'active',
        },
        {
          'id': 'root',
          'names': {'en-US': 'Module'},
          'status': 'active',
        },
        {
          'id': 'bad',
          'parent_id': 'bad',
          'names': {'en-US': 'Orphan'},
          'status': 'active',
        },
      ]);
    }
    if (path.endsWith('/resources/r/submit')) {
      submissions.add(o.headers['Idempotency-Key']! as String);
      if (failed && submissions.length == 1) {
        return ok({'code': 'internal'}, status: 503);
      }
      return ok({
        'id': 'r',
        'short_code': '1000000001',
        'revision': 9,
        'state': 'pending',
      });
    }
    if (path.endsWith('/resources/r') && o.method == 'DELETE') {
      return ok({
        'id': 'r',
        'short_code': '1000000001',
        'revision': 8,
        'state': 'removed',
      });
    }
    if (path.endsWith('/resources/r') && o.method == 'PUT') {
      writes.add(o.data as Map<String, Object?>);
      return ok({
        'id': 'r',
        'short_code': '1000000001',
        'revision': 8,
        'state': 'published',
      });
    }
    if (path.endsWith('/files/f/download-ticket')) {
      return ok({
        'download_path':
            '/api/v1/resources/1000000001/files/f/download?ticket=t',
      });
    }
    if (path.endsWith('/files/f/download')) {
      return ok({'code': 'forbidden'}, status: 403);
    }
    if (path.endsWith('/resources/1000000001')) {
      return ok({
        ...resource,
        if (locked)
          'entitlement': {'unlocked': false, 'covered_by_plan': false},
      });
    }
    if (path.endsWith('/resources')) {
      return ok({
        'items': [
          {
            ...resource,
            if (draftOnly) 'state': 'draft',
            if (pending)
              'version': {
                ...resource['version']! as Map<String, Object>,
                'state': 'pending',
              },
          },
        ],
      });
    }
    return super.handle(o);
  }

  Future<void> open(WidgetTester t, String path) async {
    await mount(t);
    unawaited(router(t).push<void>(path));
    await t.pumpAndSettle();
  }
}

Future<void> press(WidgetTester t, Finder finder) async {
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  await t.tap(finder);
  await t.pumpAndSettle();
}

void main() {
  testWidgets(
    'E10-023 direct resource draft deletion returns to owner list once',
    (t) async {
      final f = _Fixture()..draftOnly = true;
      await f.mount(t);
      f.router(t).go('/resource?mine=1&school=east&code=1000000001');
      await t.pumpAndSettle();
      await press(t, find.text(text('resources.delete')));
      await press(t, find.text(text('common.confirm')));
      expect(f.calls.where((o) => o.method == 'DELETE'), hasLength(1));
      expect(f.router(t).state.uri.path, '/resources');
      expect(f.router(t).state.uri.queryParameters['mine'], '1');
    },
  );

  testWidgets(
    'E10-001 E10-021 resource picker survives a pause and toolbar protects edits',
    (t) async {
      t.view.physicalSize = const Size(600, 2100);
      t.view.devicePixelRatio = 1;
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      final picker = PendingPicker();
      final f = _Fixture()..picker = picker;
      await f.open(t, '/upload?school=east&code=1000000001');
      await t.enterText(find.byType(TextFormField).first, 'New resource title');
      final button = find.text(text('resources.files'));
      await Scrollable.ensureVisible(t.element(button), alignment: .5);
      await t.pumpAndSettle();
      await t.tap(button);
      await t.pump();
      expect(picker.requestedImage, isFalse);
      f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pump();
      picker.select();
      f.session.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      expect(find.text('New resource title'), findsOneWidget);
      expect(
        f.calls.where((o) => o.path.endsWith('/media/uploads')),
        hasLength(1),
      );
      await t.tap(find.byTooltip('Back'));
      await t.pumpAndSettle();
      expect(find.text(text('common.leaveUnsaved')), findsOneWidget);
    },
  );

  for (final outcome in [
    'resume',
    'school',
    'denial',
    'logout',
    'closing',
    'account',
    'grants',
  ]) {
    testWidgets('asset picker waits for the foreground recheck ($outcome)', (
      t,
    ) async {
      final picker = PendingPicker();
      final files = <String, String>{};
      final f = _Fixture()..picker = picker;
      await f.mount(
        t,
        extensions: [
          StuHelperNativeExtension(
            id: 'picker',
            routes: {
              'pick': AppRouteMeta(
                titleKey: 'resources.files',
                view: (_) => AssetPicker(files, school: 'west'),
              ),
            },
          ),
        ],
      );
      f.router(t).go('/pick');
      await t.pumpAndSettle();
      await t.tap(find.text(text('resources.files')).last);
      await t.pump();
      expect(picker.requestedImage, isFalse);
      final s = f.session;
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pump();
      expect(s.foreground.value, isFalse);
      expect(s.inSystemPicker, isTrue);
      if (outcome == 'school') s.http.changeSchool('west');
      if (outcome == 'logout') {
        final logout = s.logout();
        await t.pumpAndSettle();
        await logout;
      }
      if (outcome == 'closing') f.closing = true;
      if (outcome == 'account') f.account = 'two';
      if (outcome == 'grants') f.moderator = true;
      if (outcome != 'denial') picker.select();
      await t.pump();
      final uploads = f.calls.where((o) => o.path.endsWith('/media/uploads'));
      expect(uploads, isEmpty);
      s.didChangeAppLifecycleState(AppLifecycleState.resumed);
      if (outcome == 'denial') {
        await t.pump();
        await t.pump(const Duration(milliseconds: 100));
        f.summaryStatus = 403;
        final denied = expectLater(
          s.api.moderationSummary(),
          throwsA(predicate<Object>((error) => statusOf(error) == 403)),
        );
        await t.pump();
        await t.pump(const Duration(milliseconds: 100));
        await denied;
        picker.select();
      }
      await t.pumpAndSettle();
      if (outcome == 'resume') {
        expect(s.foreground.value, isTrue);
        expect(uploads.single.uri.queryParameters, {'school': 'west'});
        expect(files, {'new-asset': 'portrait.png'});
      } else {
        expect(uploads, isEmpty);
        expect(files, isEmpty);
      }
    });
  }

  for (final hide in [false, true]) {
    testWidgets(
      'teacher asset picker retains upload on rebuild and cancels on ${hide ? "cover" : "dispose"}',
      (t) async {
        final pending = Completer<ResponseBody>();
        final files = <String, String>{};
        final browser = TestBrowser();
        final calls = <RequestOptions>[];
        final container = ProviderContainer(
          overrides: [
            sessionProvider.overrideWith(
              () => SessionController(
                picker: _Picker(),
                adapter: Transport((o) {
                  if (o.path.endsWith('/session')) return response(principal());
                  calls.add(o);
                  return pending.future;
                }),
                schoolStore: MemorySchools(),
                vault: MemoryVault(),
                browser: browser,
                receiver: browser,
              ),
            ),
          ],
        );
        addTearDown(container.dispose);
        final s = container.read(sessionProvider.notifier);
        s.http.access = 'test';
        await t.runAsync(s.recheck);
        s.http.changeSchool('east');
        var visible = true;
        late StateSetter update;
        await journeys.mount(
          t,
          s,
          'test',
          view: (_) => StatefulBuilder(
            builder: (c, set) {
              update = set;
              if (!visible && !hide) return const SizedBox.shrink();
              return TickerMode(
                enabled: visible,
                child: AssetPicker(
                  files,
                  image: true,
                  school: 'west',
                  purpose: CreateUploadBodyPurpose.teacherHomepageImage,
                ),
              );
            },
          ),
        );
        await t.tap(find.text(text('community.image')));
        await t.pump(const Duration(milliseconds: 100));
        await t.pump(const Duration(milliseconds: 100));
        final upload = calls.single;
        expect(upload.uri.queryParameters, {'school': 'west'});
        expect(upload.data, containsPair('purpose', 'teacher_homepage_image'));
        update(() {});
        await t.pump();
        expect(find.byType(LinearProgressIndicator), findsOneWidget);
        expect(upload.cancelToken?.isCancelled, isFalse);
        update(() => visible = false);
        await t.pump();
        expect(upload.cancelToken?.isCancelled, isTrue);
        pending.complete(
          response({
            'id': 'u',
            'filename': 'new.txt',
            'declared_size': 5,
            'uploaded_bytes': 5,
            'state': 'ready',
            'asset_id': 'late',
          }),
        );
        await t.pumpAndSettle();
        expect(files, isEmpty);
      },
    );
  }

  testWidgets(
    'course directories are scoped and batch selections clear with filters',
    (t) async {
      final f = _Fixture();
      await f.open(t, '/resources?school=east&course=course-0');
      expect(
        f.calls
            .where((o) => o.path.endsWith('/directories'))
            .single
            .uri
            .queryParameters['course_id'],
        'course-0',
      );
      await press(t, find.text(text('resources.batchDownload')));
      await press(t, find.text('notes.txt'));
      expect(find.textContaining('(1/50)'), findsOneWidget);
      await press(t, find.text(text('common.clearFilters')));
      expect(find.textContaining('(1/50)'), findsNothing);
      expect(
        f.calls
            .lastWhere((o) => o.path.endsWith('/resources'))
            .uri
            .queryParameters
            .containsKey('course_id'),
        isFalse,
      );
    },
  );
  testWidgets(
    'owner listing is independent of public metadata and labels pending edits',
    (t) async {
      final f = _Fixture()..pending = true;
      await f.open(t, '/resources?mine=1');
      expect(f.calls.where((o) => o.path.endsWith('/resources/meta')), isEmpty);
      expect(find.text(text('resources.withdrawEdit')), findsOneWidget);
      expect(find.text(text('resources.edit')), findsNothing);
    },
  );
  testWidgets('resource files require an explicit ticketed download', (
    t,
  ) async {
    final f = _Fixture();
    await f.open(t, '/resource?school=east&code=1000000001');
    expect(find.byType(ExpansionTile), findsNothing);
    final transfers = f.calls.where((o) => o.path.contains('/files/'));
    expect(transfers, isEmpty);
    await press(t, find.text(text('resources.download')));
    expect(transfers.map((o) => o.uri.pathSegments.last), [
      'download-ticket',
      'download',
    ]);
    expect(transfers.first.uri.queryParameters['school'], 'east');
    expect(transfers.last.uri.queryParameters['ticket'], 't');
  });
  testWidgets('locked files cannot begin a download', (t) async {
    final f = _Fixture()..locked = true;
    await f.open(t, '/resource?school=east&code=1000000001');
    expect(find.text(text('resources.download')), findsNothing);
    expect(find.text(text('resources.zip')), findsNothing);
    expect(find.text(text('error.entitlement_required')), findsOneWidget);
  });
  testWidgets(
    'draft edits preserve locked associations and numeric fields, without submitting',
    (t) async {
      final f = _Fixture();
      await f.open(t, '/upload?school=east&code=1000000001');
      await press(t, find.text(text('resources.draft')));
      expect(f.writes.single, containsPair('attributes', {'year': 2025}));
      expect(f.writes.single, containsPair('teacher_id', 't'));
      expect(f.writes.single, containsPair('directory_id', 'leaf'));
      expect(f.writes.single, containsPair('expected_revision', 7));
      expect(f.writes.single, containsPair('media_asset_ids', ['asset']));
      expect(f.submissions, isEmpty);
    },
  );
  testWidgets('an uncertain submit retries just the saved revision and key', (
    t,
  ) async {
    final f = _Fixture()..failed = true;
    await f.open(t, '/upload?school=east&code=1000000001');
    await press(t, find.text(text('common.submit')));
    await press(t, find.text(text('common.retryOriginal')));
    expect(f.writes, hasLength(1));
    expect(f.submissions, hasLength(2));
    expect(f.submissions.last, f.submissions.first);
  });
  testWidgets(
    'uses the upload receipt digest for duplicate checks and saves both assets in order',
    (t) async {
      final f = _Fixture(), browser = TestBrowser();
      final container = ProviderContainer(
        overrides: [
          sessionProvider.overrideWith(
            () => SessionController(
              picker: _Picker(),
              adapter: Transport(f.handle),
              schoolStore: MemorySchools(),
              vault: MemoryVault(),
              browser: browser,
              receiver: browser,
            ),
          ),
        ],
      );
      addTearDown(container.dispose);
      final s = container.read(sessionProvider.notifier);
      s.http.access = 'test';
      await t.runAsync(s.recheck);
      await journeys.mount(
        t,
        s,
        'resource',
        query: 'school=east&code=1000000001&mine=1',
        destinations: {'upload': upload},
      );
      await press(t, find.text(text('resources.edit')));
      await press(t, find.text(text('resources.files')));
      final duplicate = f.calls.singleWhere(
        (o) => o.path.endsWith('/duplicates'),
      );
      expect(duplicate.uri.queryParameters, {
        'course_id': 'course-0',
        'sha256': 'a' * 64,
      });
      expect(find.text(text('resources.duplicate')), findsOneWidget);
      await press(t, find.text(text('resources.draft')));
      expect(f.writes.single['media_asset_ids'], ['asset', 'new-asset']);
    },
  );
  testWidgets('a disabled school upload never exposes a write action', (
    t,
  ) async {
    final f = _Fixture()..enabled = false;
    await f.open(t, '/upload?school=east');
    expect(find.text(text('common.submit')), findsNothing);
    expect(f.writes, isEmpty);
  });
  test(
    'rejects duplicate or malformed selections before creating a package',
    () {
      final item = ResourceFile.fromJson(file);
      expect(validPackage([item, item]), isFalse);
      expect(
        fitsPackage([
          ResourceFile.fromJson({...file, 'size_bytes': -1}),
        ]),
        isFalse,
      );
    },
  );
}
