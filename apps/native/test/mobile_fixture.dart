import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/main.dart';
import 'package:stuhelper_native/platform/file_bridge.dart';

import 'fixture.dart';
import 'transport.dart';

const sampleTime = '2026-06-12T00:00:00Z';
const sampleId = '01944000-0000-7000-8000-000000000001';

Map<String, Object?> testSchool(String slug) => {
  'id': slug,
  'slug': slug,
  'name': '${slug.toUpperCase()} University',
  'short_name': '${slug.toUpperCase()} U',
  'english_name': '${slug.toUpperCase()} University',
  'code': slug.toUpperCase(),
  'description': '',
  'status': 'active',
  'revision': 1,
  'campuses': <Object>[],
  'created_at': sampleTime,
  'updated_at': sampleTime,
};

Map<String, Object?> course(int i) => {
  'aliases': <Object>[],
  'campus_id': null,
  'canonical_id': null,
  'category_id': null,
  'course_code': 'MATH ${101 + i}',
  'created_at': sampleTime,
  'credits': 3,
  'department_id': null,
  'description': '',
  'english_name': '',
  'former_codes': <Object>[],
  'former_names': <Object>[],
  'hours': 32,
  'id': 'course-$i',
  'name': [
    'Linear Algebra',
    'Discrete Mathematics',
    'Applied Statistics',
  ][i % 3],
  'nature_id': null,
  'recommendation': 'recommended',
  'review_count': 14 + i,
  'revision': 1,
  'short_code': '${1234567890 + i}',
  'status': 'active',
  'teacher_ids': <Object>[],
  'teachers': <Object>[],
  'updated_at': sampleTime,
};

Map<String, Object> sampleLesson(String date, String course, String location) =>
    {
      'course_id': sampleId,
      'course_short_code': '1234567890',
      'course_name': course,
      'start_period': 1,
      'end_period': 2,
      'location': location,
      'starts_at': '${date}T00:10:00Z',
      'ends_at': '${date}T01:40:00Z',
      'teachers': [
        {'id': 'teacher', 'short_code': '2234567890', 'name': 'A. Lin'},
      ],
    };

class PendingPicker implements FilePickerPort {
  final result = Completer<PickedFile?>();
  bool? requestedImage;

  @override
  Future<PickedFile?> pick({bool image = false}) {
    requestedImage = image;
    return result.future;
  }

  void select() => result.complete((
    name: 'portrait.png',
    size: 5,
    bytes: Stream.value(Uint8List(5)),
  ));
}

class MobileFixture {
  MobileFixture({
    this.guest = false,
    this.moderator = false,
    this.closing = false,
    this.consent = false,
    this.school = 'east',
  });
  bool guest, moderator, closing, consent;
  String? school;
  FilePickerPort? picker;
  String preferred = '';
  String dayState = 'available';
  int unread = 3;
  int summaryStatus = 200;
  String account = 'one';
  List<String> capabilities = [
    'auth.local',
    'legal',
    'catalog',
    'search',
    'reviews',
    'resources',
    'community',
    'groups',
    'notifications',
    'favorites',
    'open_platform',
    'feedback',
    'moderation',
  ];
  final calls = <RequestOptions>[];
  final store = MemorySchools();
  final vault = MemoryVault();
  late SessionController session;
  GoRouter router(WidgetTester t) =>
      GoRouter.of(t.element(find.byType(Scaffold).first));
  Map<String, Object> get count => {
    'count': unread,
    'by_box': {
      'interaction': unread,
      'review': 0,
      'verification': 0,
      'system': 0,
    },
  };

  ResponseBody handle(RequestOptions o) {
    calls.add(o);
    final p = o.uri.path;
    if (p.endsWith('/capabilities')) {
      return response({'version': 'test', 'enabled': capabilities});
    }
    if (p.endsWith('/tokens/refresh') || p.endsWith('/tokens')) {
      return response(tokens('mobile'));
    }
    if (p.endsWith('/tokens/revoke')) return response(null, status: 204);
    if (p.endsWith('/session')) {
      return response({
        ...principal(id: account, admin: moderator).toJson(),
        'display_name': 'Alex Lin',
        'consent_required': consent,
        if (closing) 'closure_effective_at': '2030-01-01T00:00:00Z',
      });
    }
    if (p.endsWith('/consents')) {
      if (o.method == 'POST') consent = false;
      return response({
        'accepted': !consent,
        'document_key': 'terms',
        'version': 'v1',
        'documents': [
          {
            'document_key': 'terms',
            'title': 'Terms',
            'version': 'v1',
            'accepted': !consent,
            'digest': '1' * 64,
            'effective_date': '2026-06-01',
          },
        ],
      });
    }
    if (p.endsWith('/schools')) {
      return response([testSchool('east'), testSchool('west')]);
    }
    if (p.endsWith('/profile/me')) {
      if (o.method == 'PATCH') preferred = o.data['preferred_school'] as String;
      return response({
        'username': 'synthetic',
        'display_name': 'Alex Lin',
        'avatar_url': '',
        'avatar_review_state': '',
        'display_name_review_state': '',
        'profile_revision': 4,
        'bio': '',
        'preferred_school': preferred,
        'preferred_locale': 'en-US',
        'username_changed_at': null,
        'closure_effective_at': null,
        'privacy_settings': {
          for (final k in [
            'avatar',
            'bio',
            'school',
            'badge',
            'department',
            'grade',
            'reviews',
            'resources',
          ])
            'show_$k': true,
        },
        'group_card_consent': {
          for (final k in [
            'school',
            'grade',
            'department',
            'name',
            'student_id',
            'gender',
            'nickname',
          ])
            k: false,
        },
      });
    }
    if (p.endsWith('/next-class-day')) {
      final lesson = sampleLesson('2026-06-12', 'Linear Algebra', 'A · 302');
      return response({
        'state': dayState,
        'reason': '',
        'time_zone': 'Asia/Shanghai',
        'today_date': '2026-06-12',
        'today_items': [lesson],
        'tomorrow_date': '2026-06-13',
        'tomorrow_items': [
          if (dayState == 'available')
            sampleLesson('2026-06-13', 'Applied Statistics', 'B · 408'),
        ],
        'date': dayState == 'available' ? '2026-06-12' : null,
        'items': [if (dayState == 'available') lesson],
      });
    }
    if (p.endsWith('/courses')) {
      final n = int.tryParse(o.uri.queryParameters['limit'] ?? '') ?? 20;
      return response({
        'facets': {
          'campuses': <Object>[],
          'categories': <Object>[],
          'departments': <Object>[],
          'natures': <Object>[],
        },
        'items': List.generate(n, course),
        'total': n,
        'next_cursor': '',
      }, tag: '"items"');
    }
    if (p.endsWith('/community/meta')) {
      return response({
        'allow_anonymous': true,
        'posts_enabled': true,
        'moderation_mode': 'published',
        'extension_channels': <Object>[],
      });
    }
    if (p.endsWith('/community/posts')) {
      return response({
        'items': [
          for (final (i, title) in [
            'Study group',
            'Campus book exchange',
            'Robotics club',
          ].indexed)
            {
              'id': 'post-$i',
              'short_code': '${3234567890 + i}',
              'school': 'east',
              'campus': 'main',
              'zone': 'square',
              'channel': 'campus',
              'title': title,
              'body': [
                'Meet in room 302 on Friday. Bring your notes.',
                'Looking for a copy of Linear Algebra.',
                'Open lab this afternoon.',
              ][i],
              'tags': <Object>[],
              'images': <Object>[],
              'author': null,
              'anonymous': true,
              'like_count': 8 + i,
              'comment_count': 3,
              'liked': false,
              'pinned': false,
              'locked': false,
              'mine': false,
              'state': 'published',
              'revision': 1,
              'created_at': sampleTime,
              'updated_at': sampleTime,
            },
        ],
      });
    }
    if (p.endsWith('/favorites/items')) {
      return response({
        'items': [
          for (final (i, name) in [
            'Linear Algebra',
            'Discrete Mathematics',
            'Applied Statistics',
          ].indexed)
            {
              'available': true,
              'folder_id': 'folder',
              'id': 'item-$i',
              'revision': 1,
              'school_slug': 'east',
              'target_code': '${1234567890 + i}',
              'target_id': 'course-$i',
              'target_kind': 'course',
              'title_snapshot': name,
            },
        ],
      });
    }
    if (p.endsWith('/resources') ||
        p.endsWith('/review-drafts') ||
        p.endsWith('/developer-apps') ||
        p.endsWith('/groups')) {
      return response({'items': <Object>[]});
    }
    if (p.endsWith('/notifications/preferences')) {
      return response({
        'revision': 1,
        'reply_enabled': true,
        'like_enabled': true,
      });
    }
    if (p.endsWith('/notifications/unread-count')) return response(count);
    if (p.endsWith('/read')) {
      unread = 0;
      return response(count);
    }
    if (p.endsWith('/notifications')) {
      // Notification timestamps use device local time. Keep the rendered wall clock fixed on CI.
      final notifiedAt = DateTime(2026, 6, 12, 8).toUtc().toIso8601String();
      return response({
        'items': [
          if (unread > 0)
            {
              'id': sampleId,
              'actor_count': 1,
              'created_at': notifiedAt,
              'updated_at': notifiedAt,
              'box': 'system',
              'kind': 'system',
              'source_module': 'open_platform',
              'target_id': sampleId,
              'target_kind': 'oauth_app',
              'target_code': '',
              'target_title': 'Campus Notes',
              'target_status': 'owner_only',
              'title_key': 'open_platform.app_approved',
              'read_at': null,
              'reason_code': '',
              'params': <String, Object>{},
            },
        ],
      });
    }
    if (p.endsWith('/moderation/summary')) {
      return response({
        'waiting': 7,
        'by_category': <String, Object>{},
        'decided': 0,
        'failed': 0,
        'kinds': <Object>[],
        'modules': <Object>[],
      }, status: summaryStatus);
    }
    if (p.endsWith('/terms')) return response([]);
    if (p.contains('/catalog/courses/')) {
      return response({'code': 'not_found'}, status: 404);
    }
    throw StateError('Unexpected request: $p');
  }

  Future<void> mount(
    WidgetTester t, {
    Locale locale = const Locale('en', 'US'),
    ThemeMode mode = ThemeMode.system,
    List<StuHelperNativeExtension> extensions = const [],
  }) async {
    if (!guest) vault.value = 'refresh-initial';
    if (school != null) store.values[guest ? '' : account] = school!;
    final browser = TestBrowser();
    final container = ProviderContainer(
      overrides: [
        extensionsProvider.overrideWithValue(extensions),
        sessionProvider.overrideWith(
          () => SessionController(
            vault: vault,
            picker: picker,
            schoolStore: store,
            adapter: Transport(handle),
            browser: browser,
            receiver: browser,
          ),
        ),
      ],
    );
    addTearDown(container.dispose);
    session = container.read(sessionProvider.notifier)..language(locale);
    session.theme.value = mode;
    await t.pumpWidget(
      UncontrolledProviderScope(
        container: container,
        child: StuHelperApp(extensions: extensions),
      ),
    );
    await t.pumpAndSettle();
  }
}

Future<void> tapKey(WidgetTester t, String key) async {
  await t.tap(find.byKey(ValueKey(key)));
  await t.pumpAndSettle();
}
