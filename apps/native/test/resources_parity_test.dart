import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_riverpod/flutter_riverpod.dart' show ProviderContainer;
import 'package:flutter_test/flutter_test.dart';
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
    if (path.endsWith('/resources/r') && o.method == 'PUT') {
      writes.add(o.data as Map<String, Object?>);
      return ok({
        'id': 'r',
        'short_code': '1000000001',
        'revision': 8,
        'state': 'published',
      });
    }
    if (path.endsWith('/files/f/preview')) {
      calls.add(o);
      return ResponseBody.fromString(
        'x' * 16384 + 'last',
        200,
        headers: {
          'content-type': ['text/plain'],
          'cache-control': ['no-store'],
          'x-stuhelper-delivery-purpose': ['memory_only'],
        },
      );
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
  testWidgets('pages text in memory and discards visible bytes on revocation', (
    t,
  ) async {
    final f = _Fixture();
    await f.open(t, '/resource?school=east&code=1000000001');
    await press(t, find.byType(ExpansionTile));
    await press(t, find.text(text('common.next')));
    expect(find.text('last'), findsOneWidget);
    f.session.http.invalidateAuthorization();
    await t.pumpAndSettle();
    expect(find.text('last'), findsNothing);
    expect(f.calls.where((o) => o.path.endsWith('/preview')), hasLength(1));
  });
  testWidgets('locked files cannot begin a memory preview', (t) async {
    final f = _Fixture()..locked = true;
    await f.open(t, '/resource?school=east&code=1000000001');
    expect(find.byType(ExpansionTile), findsNothing);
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
