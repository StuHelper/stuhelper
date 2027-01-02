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
  'my_schedule_enabled': true,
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

Finder shIcon(ShIconName name) => find.byWidgetPredicate(
  (widget) => widget is ShIcon && widget.name == name,
  description: 'ShIcon $name',
);

class MobileFixture {
  MobileFixture({
    this.guest = false,
    this.gallery = false,
    this.gated = false,
    this.moderator = false,
    this.closing = false,
    this.consent = false,
    this.multipleDocuments = false,
    this.school = 'east',
  });
  bool guest, moderator, closing, consent;
  final bool gated, gallery;
  final bool multipleDocuments;
  String? school;
  FilePickerPort? picker;
  String preferred = '';
  String dayState = 'available';
  int unread = 3;
  int postImages = 0;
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

  FutureOr<ResponseBody> dispatch(RequestOptions o) => handle(o);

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
          if (multipleDocuments) ...[
            {
              'document_key': 'privacy',
              'version': 'v2',
              'title': '',
              'accepted': !consent,
              'digest': '2' * 64,
              'effective_date': '2026-06-01',
            },
            {
              'document_key': 'guide',
              'version': 'v3',
              'title': 'Community guide',
              'accepted': true,
              'digest': '3' * 64,
              'effective_date': '2026-06-01',
            },
          ],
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
    if (gated &&
        [
          '/next-class-day',
          '/courses',
          '/resources',
          '/community/posts',
        ].any(p.endsWith)) {
      return response({'code': 'eligibility_required'}, status: 403)
        ..headers['x-eligibility-missing'] = ['campus'];
    }
    if (p.endsWith('/next-class-day')) {
      final lesson = sampleLesson('2026-06-12', 'Linear Algebra', 'A · 302');
      return response({
        'state': dayState,
        'reason': '',
        'time_zone': 'Asia/Shanghai',
        'today_date': '2026-06-12',
        'today_items': [
          lesson,
          if (gallery)
            {
              ...sampleLesson('2026-06-12', 'Data Structures', 'B · 408'),
              'course_id': 'course-2',
              'course_short_code': '1234567892',
              'start_period': 3,
              'end_period': 4,
              'starts_at': '2026-06-12T02:10:00Z',
              'ends_at': '2026-06-12T03:40:00Z',
            },
        ],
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
          'categories': <Object>[
            if (gallery) {'id': 'math', 'name': 'Math', 'count': n},
          ],
          'departments': <Object>[],
          'natures': <Object>[],
        },
        'items': [
          for (var i = 0; i < n; i++)
            {
              ...course(i),
              if (gallery && i.isEven) 'recommendation': 'strongly_recommended',
              if (gallery) 'category_id': 'math',
            },
        ],
        'total': n,
        'next_cursor': '',
      }, tag: '"items"');
    }
    if (gallery && p.endsWith('/teachers')) {
      return response({
        'facets': {'campuses': <Object>[], 'departments': <Object>[]},
        'next_cursor': '',
        'total': 6,
        'items': [
          for (final (i, name) in [
            'A. Lin',
            'S. Lee',
            'J. Kim',
            'T. Park',
            'B. Chen',
            'R. Wu',
          ].indexed)
            {
              'id': 'teacher-$i',
              'short_code': '${2234567890 + i}',
              'name': name,
              'title': 'Professor',
              'avatar_url': '',
              'campus_id': null,
              'department_id': null,
              'canonical_id': null,
              'aliases': <String>[],
              'bio': '',
              'homepage_url': '',
              'created_at': sampleTime,
              'updated_at': sampleTime,
              'revision': 1,
              'status': 'active',
              'course_count': 2,
              'review_count': 12 + i,
              'recommendation': i.isEven
                  ? 'strongly_recommended'
                  : 'recommended',
            },
        ],
      });
    }
    if (gallery && p.endsWith('/resources')) {
      return response({
        'items': [
          for (final (i, format) in ['pdf', 'pptx'].indexed)
            {
              'id': 'file-$i',
              'short_code': '${4234567890 + i}',
              'school': 'east',
              'campus': 'main',
              'course_id': 'course-$i',
              'course_name': course(i)['name'],
              'uploader': null,
              'mine': false,
              'state': 'published',
              'access': 'public',
              'revision': 1,
              'version': {
                'id': 'v-$i',
                'version_no': 1,
                'state': 'published',
                'title': i == 0 ? 'Problem set solutions' : 'Lecture slides',
                'category_id': 'math',
                'access': 'public',
                'origin_kind': 'original',
                'files': [
                  {
                    'id': 'f-$i',
                    'display_name': 'notes.$format',
                    'size_bytes': 1048576 * (i + 1),
                    'mime_type': i == 0 ? 'application/pdf' : 'application/vnd.openxmlformats-officedocument.presentationml.presentation',
                    'sha256': 'a' * 64,
                  },
                ],
              },
            },
        ],
      });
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
            if (gallery) ...[
              'Secondhand textbooks',
              'Project partners',
              'Lab hours',
            ],
          ].indexed)
            {
              'id': 'post-$i',
              'short_code': '${3234567890 + i}',
              'school': 'east',
              'campus': 'main',
              'zone': 'square',
              'channel': gallery
                  ? [
                      'course',
                      'campus',
                      'resource',
                      'market',
                      'team',
                      'errand',
                    ][i]
                  : 'campus',
              if (gallery && i == 0)
                'linked_card': {
                  'kind': 'course',
                  'id': 'course-0',
                  'code': '1234567890',
                  'available': true,
                  'title': 'Linear Algebra',
                },
              'title': title,
              'body': [
                'Meet in room 302 on Friday. Bring your notes.',
                'Looking for a copy of Linear Algebra.',
                'Open lab this afternoon.',
                if (gallery) ...[
                  'Available near the library',
                  'Join our design team',
                  'When does the lab close?',
                ],
              ][i],
              'tags': <Object>[],
              'images': [
                if (i == 0)
                  for (var j = 0; j < postImages; j++)
                    {
                      'media_asset_id': '01944000-0000-7000-8000-00000000000$j',
                      'mime_type': 'image/png',
                      'size_bytes': 128,
                    },
              ],
              'author': null,
              'anonymous': true,
              'like_count': 8 + i,
              'comment_count': 3,
              'liked': gallery && i.isEven,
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
              'target_kind': gallery
                  ? ['course', 'resource', 'teacher'][i]
                  : 'course',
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
      // Use the same instant as the fixed display clock, independent of CI timezone.
      final notifiedAt = DateTime.utc(2026, 6, 12, 0, 33).toIso8601String();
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
            deviceId: () async => 'f0b4be6cdb86050815e4b629c80fcdd2',
            adapter: Transport(dispatch),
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
        child: StuHelperApp(
          extensions: extensions,
          clock: () => DateTime.utc(2026, 6, 12, 0, 45),
        ),
      ),
    );
    await t.pumpAndSettle();
  }
}

Future<void> tapKey(WidgetTester t, String key) async {
  await t.tap(find.byKey(ValueKey(key)));
  await t.pumpAndSettle();
}
