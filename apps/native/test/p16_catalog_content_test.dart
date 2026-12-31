import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/catalog/rating_display.dart';

import 'mobile_fixture.dart';
import 'golden_test.dart' show loadGoldenFonts, viewport;
import 'transport.dart';

const _en = Locale('en', 'US');
const _zh = Locale('zh', 'CN');
const _bands = [
  'recommendation',
  'quality',
  'difficulty',
  'workload',
  'grading',
];
const _term = {
  'school_id': 'west',
  'id': 'term',
  'code': '26',
  'name': 'Spring',
  'status': 'active',
  'revision': 1,
  'starts_on': '2026-01-01',
  'ends_on': '2026-06-30',
};
const _teacher = {
  'id': 'teacher',
  'short_code': '2234567890',
  'name': 'A. Lin',
  'title': 'Professor',
  'avatar_url': '',
  'aliases': ['Lin A.'],
  'bio': '',
  'campus_id': null,
  'canonical_id': null,
  'department_id': null,
  'homepage_url': '',
  'created_at': sampleTime,
  'updated_at': sampleTime,
  'revision': 1,
  'status': 'active',
};
const _enrollment = {
  'id': 'entry',
  'course_id': 'course-0',
  'course_short_code': '1234567890',
  'course_code': 'M101',
  'course_name': 'Math',
  'class_name': '',
  'class_code': '',
  'school': 'west',
  'school_id': 'west',
  'term_id': 'term',
  'term_name': 'Spring',
  'teachers': <Object>[],
  'teacher_ids': <Object>[],
  'external_ref': '',
  'source': 'manual',
  'created_at': sampleTime,
  'updated_at': sampleTime,
};
final _review = {
  'id': 'entry',
  'short_code': '4234567890',
  'kind': 'course',
  'school': 'west',
  'school_id': 'west',
  'campus': 'main',
  'state': 'published',
  'signed': false,
  'revision': 1,
  'can_teacher_reply': false,
  'can_republish': false,
  'can_appeal': false,
  'created_at': sampleTime,
  'updated_at': sampleTime,
  'teacher_reply': false,
  'disclosures': <Object>[],
  'downvotes': 0,
  'enrollment_verified': false,
  'featured': false,
  'folded': false,
  'low_score_fold_threshold': -5,
  'mine': false,
  'moderation_reason_code': '',
  'my_vote': 0,
  'reply_count': 1,
  'show_teacher_badge': false,
  'target_id': 'course-0',
  'target_kind': 'course',
  'target_name': 'Object name',
  'target_short_code': '1234567890',
  'teacher_ids': <Object>[],
  'teacher_names': <Object>[],
  'term_name': '',
  'title': 'My title',
  'upvotes': 0,
  'body': 'Review body',
  'appends': <Object>[],
  'ratings': {for (final key in _bands) key: 4},
};

Map<String, Object> _summary(int count, {String target = 'course-0'}) => {
  'target_id': target,
  'target_kind': 'course',
  'terms': <Object>[],
  'review_count': count,
  'rated_count': count,
  'recommendation': count < 3 ? 'unrated' : 'recommended',
  'averages': {
    'recommendation': 1.25,
    'quality': 4.5,
    'difficulty': 1.49,
    'workload': 2.6,
    'grading': 3.49,
  },
  'distribution': {
    for (final key in _bands) key: [0, 0, 0, 0, 0],
  },
  'assessment_methods': <String, int>{},
};

class _Content extends MobileFixture {
  String reviewState = 'published';
  bool allowed = false;
  bool failDraftOnce = false;
  Completer<void>? saveGate;
  @override
  FutureOr<ResponseBody> dispatch(RequestOptions o) {
    final result = handle(o);
    if (o.method == 'PATCH' &&
        o.path.endsWith('/review-drafts/saved') &&
        saveGate != null) {
      return saveGate!.future.then((_) => result);
    }
    return result;
  }

  int sampleCount = 3;
  String draftKind = 'course', target = 'West subject';
  bool enrolled = false, revokeOnSave = false;
  bool extraTerm = false, hasClass = false;
  String? enrolledClass;
  String? failed;
  int errorStatus = 500;
  Map<String, Object> get draft => {
    'id': 'saved',
    'school': 'west',
    'kind': draftKind,
    'target_id': 'west-target',
    'target_kind': draftKind == 'mentor' ? 'teacher' : 'course',
    'target_name': target,
    if (draftKind == 'reply') 'root_id': 'root',
    'revision': 2,
    'withdrawn': false,
    'created_at': sampleTime,
    'updated_at': sampleTime,
    'expires_at': '2030-01-01T00:00:00Z',
    'payload': {
      'body': 'Saved writing',
      if (draftKind == 'course') ...{
        'term_id': 'term',
        'ratings': _review['ratings'],
      },
    },
  };

  @override
  ResponseBody handle(RequestOptions o) {
    final path = o.uri.path;
    final params = o.uri.queryParameters;
    ResponseBody ok(Object value) {
      calls.add(o);
      return response(value);
    }

    if (failed != null && path.endsWith(failed!)) {
      calls.add(o);
      return response({'code': 'forbidden'}, status: errorStatus);
    }
    if (path.endsWith('/courses') || path.endsWith('/teachers')) {
      final teachers = path.endsWith('/teachers');
      return ok({
        'facets': {
          'campuses': <Object>[],
          'departments': <Object>[],
          if (!teachers) ...{'categories': <Object>[], 'natures': <Object>[]},
        },
        'total': 3,
        'next_cursor': '',
        'items': [
          for (final (i, n) in [0, 1, 3].indexed)
            {
              if (teachers) ...{
                ..._teacher,
                'name': 'Teacher $i',
                'course_count': 0,
              } else
                ...course(i),
              'review_count': n,
              'recommendation': n == 3 ? 'recommended' : 'unrated',
            },
        ],
      });
    }
    if (path.contains('/catalog/')) {
      final teachers = path.contains('/teachers/');
      return ok({
        'school': testSchool('west')..remove('campuses'),
        'campus': {'name': 'West campus', 'slug': 'main', 'id': 'main'},
        if (teachers) ...{
          'courses': <Object>[],
          'teacher': _teacher,
        } else ...{
          'nature': {'id': 'required', 'name': 'Required course'},
          'course': course(0)
            ..remove('teachers')
            ..remove('teacher_ids')
            ..remove('review_count')
            ..remove('recommendation')
            ..['aliases'] = ['Algebra A']
            ..['english_name'] = 'Algebra in English',
          'teachers': <Object>[],
        },
      });
    }
    if (path.endsWith('/visit')) return ok({'course_id': 'course-0'});
    if (path.endsWith('/homepage')) {
      return ok({
        'can_manage': false,
        'contacts_available': false,
        'contacts_revealed': false,
        'page_visibility': 'visible',
        'profile': {
          'name': 'Teacher profile',
          'body_media': <Object>[],
          'extra_fields': <Object>[],
          'sections': <Object>[],
          'supervisors': <Object>[],
        },
        'teacher_id': 'teacher',
        'teacher_short_code': '2234567890',
      });
    }
    if (path.endsWith('/teacher-notes')) {
      return ok({'can_edit': false, 'items': <Object>[]});
    }
    if (path.endsWith('/offerings')) {
      return ok([
        {
          'id': 'offering',
          'course_id': 'course-0',
          'school_id': 'west',
          'status': 'active',
          'revision': 1,
          'external_ref': '',
          'term_id': 'term',
          'term_code': '26',
          'term_name': 'Spring',
          'term_starts_on': '2026-01-01',
          'term_ends_on': '2026-06-30',
          'classes': [
            if (hasClass)
              {
                'id': 'class-A',
                'class_code': 'A',
                'name': 'Section A',
                'revision': 1,
                'status': 'active',
                'external_ref': '',
                'term_course_id': 'offering',
                'schedules': <Object>[],
                'teachers': [
                  {
                    'name': 'Lin',
                    'role': 'instructor',
                    'short_code': '2234567890',
                    'id': 'teacher',
                  },
                ],
              },
          ],
        },
      ]);
    }
    if (path.endsWith('/enrollments/entry') && o.method == 'DELETE') {
      calls.add(o);
      enrolled = false;
      return response(null, status: 204);
    }
    if (path.endsWith('/enrollments')) {
      if (o.method == 'POST') {
        enrolled = true;
        enrolledClass = o.data['class_id'] as String?;
        return ok({
          ..._enrollment,
          if (enrolledClass != null) 'class_id': enrolledClass,
        });
      }
      return ok([
        if (enrolled)
          {
            ..._enrollment,
            if (enrolledClass != null) 'class_id': enrolledClass,
          },
      ]);
    }
    if (path.endsWith('/recent-courses')) {
      return ok([
        {
          'course_id': 'course-0',
          'school': 'west',
          'short_code': '1234567890',
          'course_code': 'C1',
          'name': 'Math',
          'department': 'Sciences',
          'english_name': '',
          'credits': 3,
          'visited_at': sampleTime,
        },
      ]);
    }
    if (path.endsWith('/reviews/summary')) return ok(_summary(sampleCount));
    if (path.endsWith('/reviews/summaries')) {
      return ok({
        'items': [
          for (final id in params['ids']!.split(','))
            _summary([0, 1, 3][int.parse(id.split('-').last)], target: id),
        ],
      });
    }
    if (path.endsWith('/reviews')) {
      return ok({
        'items': [
          _review,
          {
            ..._review,
            'id': 'another',
            'title': 'Signed',
            'signed': true,
            'author': null,
          },
        ],
        'next_cursor': '',
      });
    }
    if (path.endsWith('/me/reviews/entry')) {
      return ok({
        ..._review,
        'mine': true,
        'state': reviewState,
        'term_id': 'term',
        'edit_until': '2033-12-01T00:00:00Z',
        'grade': {'scale': 'percent', 'value': 88},
        'assessment_method': 'closed_book',
        'can_appeal': allowed,
        'can_republish': allowed,
      });
    }
    if (path.endsWith('/reviews/4234567890/actions')) {
      return ok({'revision': 2, 'state': reviewState});
    }
    if (path.endsWith('/reviews/4234567890') && o.method == 'PATCH') {
      return ok({..._review, 'revision': 2, 'mine': true});
    }
    if (path.endsWith('/reviews/4234567890')) {
      return ok({..._review, 'replies': <Object>[]});
    }
    if (path.endsWith('/replies') && o.method == 'POST') {
      calls.add(o);
      return response({'code': 'internal'}, status: 503);
    }
    if (path.endsWith('/replies')) {
      return ok({
        'items': [
          {..._review, 'kind': 'reply', 'title': '', 'body': 'Reply body'},
        ],
        'next_cursor': '',
      });
    }
    if (path.endsWith('/reviews/composer')) {
      return ok({
        'target_id': params['target_id'],
        'draft_ids': <Object>[],
        'entry_ids': <Object>[],
        'eligible': true,
        'enrollment_verified': false,
        'enrollment_sync_active': false,
        'enrolled_teacher_ids': <Object>[],
        'teachers': <Object>[],
        'terms': [_term],
        'term_teacher_ids': {'term': <Object>[]},
      });
    }
    if (path.endsWith('/review-drafts/saved') && o.method == 'DELETE') {
      calls.add(o);
      return response({'code': 'conflict'}, status: 409);
    }
    if (path.endsWith('/review-drafts/saved')) {
      final result = ok({
        ...draft,
        if (o.method == 'PATCH') ...{
          'revision': 3,
          if (revokeOnSave) 'target_name': '',
        },
      });
      return result;
    }
    if (path.endsWith('/review-drafts/saved/publish')) return ok(_review);
    if (path.endsWith('/review-drafts') && o.method == 'POST') {
      if (failDraftOnce) {
        failDraftOnce = false;
        calls.add(o);
        return response({'code': 'internal'}, status: 503);
      }
      return ok(draft);
    }
    if (path.endsWith('/review-drafts')) {
      return ok({
        'items': [draft],
      });
    }
    if (path.endsWith('/terms')) {
      return ok([
        _term,
        if (extraTerm) {..._term, 'name': 'Fall', 'id': 'fall'},
      ]);
    }
    if (path.endsWith('/me/schedule')) {
      return ok({
        'items': [
          for (final day in [1, 7])
            {
              'course_name': 'Lesson $day',
              'class_name': '',
              'course_short_code': '1234567890',
              'course_code': 'M101',
              'enrollment': {..._enrollment, 'id': 'entry-$day'},
              'meetings': [
                {
                  'weekday': day,
                  'id': 'meeting-$day',
                  'weeks': [1],
                  'time_text': '08:00',
                  'revision': 1,
                  'location': 'Room',
                },
              ],
            },
        ],
      });
    }
    if (path.endsWith('/community/posts/3234567890')) {
      return ok({
        'id': 'post',
        'short_code': '3234567890',
        'school': 'east',
        'campus': 'main',
        'zone': 'square',
        'channel': 'campus',
        'title': 'Thread',
        'body': 'Post body',
        'images': <Object>[],
        'tags': <Object>[],
        'author': null,
        'anonymous': true,
        'anonymous_label': 'anon42',
        'like_count': 0,
        'comment_count': 1,
        'liked': false,
        'locked': false,
        'pinned': false,
        'mine': false,
        'revision': 1,
        'state': 'published',
        'created_at': sampleTime,
        'updated_at': sampleTime,
      });
    }
    if (path.endsWith('/comments')) {
      return ok({
        'items': [
          {
            'anonymous': false,
            'author': null,
            'body': 'Comment body',
            'campus': 'main',
            'created_at': sampleTime,
            'updated_at': sampleTime,
            'id': 'comment',
            'is_post_author': false,
            'mine': false,
            'post_id': 'post',
            'revision': 1,
            'school': 'east',
            'short_code': '3234567890',
            'state': 'published',
          },
        ],
      });
    }
    if (path.endsWith('/resources/5234567890')) {
      return ok({
        'id': 'doc',
        'short_code': '5234567890',
        'school': 'east',
        'campus': 'main',
        'course_id': 'course',
        'course_name': 'Math',
        'uploader': null,
        'mine': false,
        'state': 'published',
        'access': 'restricted',
        'revision': 1,
        'version': {
          'id': 'version',
          'version_no': 1,
          'state': 'published',
          'title': 'Notes',
          'origin_kind': 'unknown',
          'category_id': 'category',
          'access': 'restricted',
          'files': [
            {
              'id': 'file',
              'display_name': 'notes.txt',
              'mime_type': 'text/plain',
              'sha256': 'digest',
              'size_bytes': 5,
            },
          ],
        },
      });
    }
    return super.handle(o);
  }

  Iterable<RequestOptions> requests(String suffix) =>
      calls.where((o) => o.uri.path.endsWith(suffix));
  Future<void> open(
    WidgetTester t,
    String route, {
    Locale locale = _en,
    ThemeMode mode = ThemeMode.system,
  }) async {
    await mount(
      t,
      locale: locale,
      mode: mode,
      extensions: [
        StuHelperNativeExtension(
          id: 'content',
          i18nBundles: const {
            'en-US': {
              'academic.draft.context': '{school} · {target}',
              'academic.draft.targetUnavailable': 'Unavailable target',
              'academic.author.unavailable': 'Unavailable author',
              'community.anonymousLabel': 'Anonymous · {label}',
              'compare.mobileDescription': 'Choose up to four courses',
              'compare.mobileEmpty': 'Pick a course',
            },
          },
          protectedContentBuilder: (
            _,
            child, {
            required sliver,
            required active,
          }) => KeyedSubtree(key: const ValueKey('protected'), child: child),
        ),
      ],
    );
    router(t).go(route);
    await t.pumpAndSettle();
  }
}

final _protected = find.byKey(const ValueKey('protected'));
Finder _underProtection(Finder child) =>
    find.descendant(of: _protected, matching: child);
String _text(
  WidgetTester t,
  String key, [
  Map<String, Object?> args = const {},
]) => t.element(find.byType(ShPageScaffold).first).tr(key, args);

const _subject = '/subject?school=east&kind=course&code=1234567890';
const _editor = '/editor?school=east&kind=teacher&id=wrong&draft=saved';

Future<void> _tap(WidgetTester t, Finder button) async {
  if (button.evaluate().isEmpty) {
    await t.scrollUntilVisible(
      button,
      180,
      scrollable: find.byType(Scrollable).first,
    );
  }
  await Scrollable.ensureVisible(t.element(button), alignment: .5);
  await t.pumpAndSettle();
  await t.tap(button);
  await t.pumpAndSettle();
}

void main() {
  for (final withdrawn in [true, false]) {
    testWidgets(
      'E10-012 H02-001 clearing grade and assessment is explicit, withdrawn=$withdrawn',
      (t) async {
        final f = _Content()
          ..reviewState = withdrawn ? 'withdrawn' : 'published';
        await f.open(t, '/editor?school=west&reviewId=entry');
        for (final pair in [
          ('academic.grade.scales.percent', 'academic.grade.scales.none'),
          ('academic.assessment.methods.closed_book', 'common.notSpecified'),
        ]) {
          await _tap(t, find.text(_text(t, pair.$1)).first);
          await _tap(t, find.text(_text(t, pair.$2)).last);
        }
        await _tap(
          t,
          find
              .text(
                _text(
                  t,
                  withdrawn ? 'academic.review.saveWithdrawn' : 'common.save',
                ),
              )
              .last,
        );
        final sent = f.calls.singleWhere(
          (r) =>
              r.method == (withdrawn ? 'POST' : 'PATCH') &&
              r.uri.path.contains('/reviews/4234567890'),
        );
        final data = withdrawn ? sent.data['input'] : sent.data;
        expect(data, containsPair('clear_grade', true));
        expect(data, containsPair('clear_assessment', true));
        expect(data, isNot(contains('grade')));
        expect(data, isNot(contains('assessment_method')));
        expect(f.router(t).state.uri.path, '/drafts');
      },
    );
  }
  for (final allowed in [true, false]) {
    for (final state in ['flagged', 'withdrawn']) {
      testWidgets(
        'E10-011 B06-004 owner action follows server $state allowed=$allowed',
        (t) async {
          final f = _Content()
            ..reviewState = state
            ..allowed = allowed;
          await f.open(t, '/myReview?id=entry&school=west');
          expect(find.text('My title'), findsOneWidget);
          final k = state == 'flagged'
              ? 'me.appeal'
              : 'academic.review.republish';
          expect(
            find.text(_text(t, k)),
            allowed ? findsOneWidget : findsNothing,
          );
        },
      );
    }
  }
  testWidgets(
    'E10-022 draft deletion deletes saved draft and reloads without another delete',
    (t) async {
      final f = _Content();
      await f.open(t, '/drafts?tab=drafts');
      await _tap(t, find.text(_text(t, 'me.deleteDraft')));
      await _tap(t, find.text(_text(t, 'common.confirm')));
      expect(f.requests('/review-drafts/saved'), hasLength(1));
      expect(f.requests('/review-drafts'), hasLength(2));
    },
  );
  testWidgets('E10-014 reply retry uses the same key for the same text', (
    t,
  ) async {
    final f = _Content();
    await f.open(t, '/review?code=4234567890');
    await _tap(t, find.byTooltip(_text(t, 'academic.review.reply')).last);
    await t.enterText(find.byType(TextFormField).last, 'Retry my reply');
    await t.pumpAndSettle();
    final submit = find.widgetWithText(Run, _text(t, 'common.submit'));
    await _tap(t, submit);
    await _tap(t, submit);
    final calls = f
        .requests('/replies')
        .where((o) => o.method == 'POST')
        .toList();
    expect(calls, hasLength(2));
    expect(calls.first.headers['Idempotency-Key'], isNotEmpty);
    expect(
      calls.last.headers['Idempotency-Key'],
      calls.first.headers['Idempotency-Key'],
    );
    expect(find.text('Retry my reply'), findsOneWidget);
  });
  testWidgets('E10-014 uncertain draft creation reuses the write key', (
    t,
  ) async {
    final f = _Content()..failDraftOnce = true;
    await f.open(t, '/editor?school=west&kind=course&id=west-target');
    final button = find.text(_text(t, 'academic.editor.saveDraft'));
    await _tap(t, button);
    await _tap(t, button);
    final calls = f
        .requests('/review-drafts')
        .where((o) => o.method == 'POST')
        .toList();
    expect(calls, hasLength(2));
    expect(calls.first.headers['Idempotency-Key'], isNotEmpty);
    expect(
      calls.last.headers['Idempotency-Key'],
      calls.first.headers['Idempotency-Key'],
    );
  });
  testWidgets(
    'E10-002 E10-023 draft publication locks keyboard input and direct entry leaves after success',
    (t) async {
      final f = _Content()..saveGate = Completer<void>();
      await f.open(t, _editor);
      final publish = find.text(_text(t, 'academic.editor.publish'));
      await t.ensureVisible(publish);
      await t.pumpAndSettle();
      await t.tap(publish);
      await t.pump();
      await t.pump(const Duration(milliseconds: 100));
      expect(
        f.requests('/review-drafts/saved').where((o) => o.method == 'PATCH'),
        hasLength(1),
      );
      expect(f.requests('/review-drafts/saved/publish'), isEmpty);
      expect(find.byType(Input), findsWidgets);
      expect(
        t.widgetList<Input>(find.byType(Input)).every((e) => e.readOnly),
        isTrue,
      );
      f.saveGate!.complete();
      await t.pump();
      await t.pumpAndSettle();
      expect(f.requests('/review-drafts/saved/publish'), hasLength(1));
      expect(f.router(t).state.uri.path, '/drafts');
    },
  );
  testWidgets(
    'E10-021 E09-002 H02-002 direct editor home honors unsaved confirmation',
    (t) async {
      final f = _Content();
      await f.open(t, _editor);
      await t.enterText(
        find.widgetWithText(TextFormField, 'Saved writing'),
        'Locally edited',
      );
      await t.pumpAndSettle();
      await t.tap(find.byTooltip(_text(t, 'common.goHome')));
      await t.pumpAndSettle();
      expect(find.text(_text(t, 'common.leaveUnsaved')), findsOneWidget);
      await _tap(t, find.text(_text(t, 'common.cancel')));
      expect(find.text('Locally edited'), findsOneWidget);
    },
  );

  test('only server verdicts unlock the five rounded display levels', () {
    expect(ratingLevels(null), isNull);
    for (final (verdict, level) in [
      ('unrated', 0),
      ('not_recommended', 2),
      ('average', 3),
      ('recommended', 4),
      ('strongly_recommended', 5),
    ]) {
      final actual = ratingLevels(
        ReviewSummary.fromJson({..._summary(20), 'recommendation': verdict}),
      );
      expect(
        actual,
        level == 0
            ? null
            : {
                'recommendation': level,
                'quality': 5,
                'difficulty': 1,
                'workload': 3,
                'grading': 3,
              },
      );
    }
  });

  for (final route in ['/courses', '/teachers']) {
    testWidgets('$route separates no reviews, unrated and rated', (t) async {
      final f = _Content();
      await f.open(t, route, locale: _zh);
      final dict = dictionaries[_zh]!;
      final none = dict['browse.noReviews']!;
      expect(find.textContaining(none), findsOneWidget);
      expect(
        find.textContaining(
          dict['browse.reviewCount']!.replaceAll('{p0}', '0'),
        ),
        findsNothing,
      );
      expect(
        find.textContaining(
          dict['browse.reviewCount']!.replaceAll('{p0}', '1'),
        ),
        findsOneWidget,
      );
      expect(
        find.textContaining(dict['browse.levelRecommended']!),
        findsOneWidget,
      );
      expect(_protected, findsNothing);
    });
  }

  for (final count in [0, 1, 3]) {
    testWidgets('summary $count uses only server-approved bands', (t) async {
      final f = _Content()..sampleCount = count;
      await f.open(t, _subject);
      expect(find.byType(ShErrorCard), findsNothing);
      await t.drag(find.byType(CustomScrollView), const Offset(0, -420));
      await t.pumpAndSettle();
      final bars = t.widgetList<LinearProgressIndicator>(
        find.byType(LinearProgressIndicator),
      );
      if (count == 3) {
        expect(bars.map((b) => b.value), [.8, 1, .2, .6, .6]);
        expect(
          find.text(_text(t, 'academic.ratings.recommendation.level4')),
          findsOneWidget,
        );
      } else {
        expect(bars, isEmpty);
        expect(
          find.text(
            _text(
              t,
              count == 0 ? 'browse.noReviews' : 'academic.ratings.insufficient',
            ),
          ),
          findsOneWidget,
        );
      }
      expect(find.textContaining('1.25'), findsNothing);
    });
  }

  testWidgets(
    'course search precedes comparison, no exact means for any sample size',
    (t) async {
      final f = _Content();
      await f.open(t, '/compare?school=east');
      expect(
        t.getTopLeft(find.byType(ShSearchField)).dy,
        lessThan(t.getTopLeft(find.text(_text(t, 'compare.mobileEmpty'))).dy),
      );
      expect(find.text(_text(t, 'compare.mobileDescription')), findsOneWidget);
      for (final i in [0, 1, 2]) {
        final name = course(i)['name']! as String;
        await _tap(
          t,
          find.descendant(
            of: find.widgetWithText(ListTile, name),
            matching: find.byType(TextButton),
          ),
        );
      }
      expect(find.text(_text(t, 'browse.noReviews')), findsOneWidget);
      expect(
        find.text(_text(t, 'academic.stats.reviews', {'count': 1})),
        findsOneWidget,
      );
      expect(find.text('1.25'), findsNothing);
      expect(find.text('4.50'), findsNothing);
      expect(
        find.text(_text(t, 'academic.ratings.recommendation.level4')),
        findsOneWidget,
      );
      expect(
        find.text(_text(t, 'academic.ratings.quality.level5')),
        findsOneWidget,
      );
      expect(
        f
            .requests('/reviews/summaries')
            .every((o) => o.uri.queryParameters['target_kind'] == 'course'),
        isTrue,
      );
      await _tap(t, find.text(_text(t, 'compare.clear')));
      expect(find.byType(DataTable), findsNothing);
    },
  );

  testWidgets(
    'one offering card, authoritative school, one refresh on enrollment',
    (t) async {
      final f = _Content();
      await f.open(t, _subject);
      for (final text in [
        _text(t, 'academic.subject.credits', {'credits': 3}),
        '32',
        'Required course',
        'West campus',
        'Algebra in English',
        'Algebra A',
      ]) {
        expect(
          _underProtection(find.textContaining(text)),
          findsOneWidget,
          reason: text,
        );
      }
      expect(_underProtection(find.byType(SliverAppBar)), findsNothing);
      await _tap(t, find.text(_text(t, 'schedule.addCourse')));
      expect(find.byType(BottomSheet), findsNothing);
      expect(find.text('Spring').hitTestable(), findsOneWidget);
      expect(f.requests('/offerings'), hasLength(1));
      expect(f.requests('/enrollments'), hasLength(1));
      await _tap(
        t,
        find.text(_text(t, 'academic.offerings.addToSchedule')).last,
      );
      expect(f.requests('/offerings'), hasLength(2));
      expect(
        f.requests('/enrollments').where((o) => o.method == 'GET'),
        hasLength(2),
      );
      expect(
        f
            .requests('/enrollments')
            .singleWhere((o) => o.method == 'POST')
            .data['school'],
        'west',
      );
      expect(
        find.text(_text(t, 'academic.offerings.inSchedule')),
        findsOneWidget,
      );
      expect(f.requests('/visit'), hasLength(1));
      expect(
        find.descendant(
          of: find.byType(SliverAppBar),
          matching: find.textContaining('Linear Algebra'),
        ),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'teacher title and aliases are local to this object without comparison',
    (t) async {
      final f = _Content();
      await f.open(t, '/subject?kind=teacher&code=2234567890');
      expect(_underProtection(find.textContaining('Lin A.')), findsOneWidget);
      expect(_underProtection(find.text('Teacher profile')), findsOneWidget);
      expect(
        find.descendant(
          of: find.byType(SliverAppBar),
          matching: find.textContaining('A. Lin'),
        ),
        findsOneWidget,
      );
      expect(find.text(_text(t, 'compare.add')), findsNothing);
      expect(f.requests('/offerings'), isEmpty);
    },
  );

  testWidgets(
    'recent courses use the returned school for display and navigation',
    (t) async {
      final f = _Content();
      await f.open(t, '/recentCourses');
      expect(find.textContaining('WEST University'), findsOneWidget);
      expect(find.textContaining('west ·'), findsNothing);
      await _tap(t, find.text(_text(t, 'compare.add')));
      expect(f.requests('/west/reviews/summaries'), hasLength(1));
    },
  );

  testWidgets(
    'mixed review list shows the target and distinguishes missing signed author',
    (t) async {
      final f = _Content();
      await f.open(t, '/reviews');
      expect(find.text('My title'), findsOneWidget);
      expect(find.textContaining('Object name'), findsNWidgets(2));
      expect(
        find.textContaining(_text(t, 'academic.author.anonymous')),
        findsOneWidget,
      );
      expect(
        find.textContaining(_text(t, 'academic.author.unavailable')),
        findsOneWidget,
      );
      expect(find.textContaining('4/5'), findsNothing);
      expect(_protected, findsNothing);
    },
  );

  testWidgets(
    'only thread content is protected, never a reply error or actions',
    (t) async {
      final f = _Content()..failed = '/replies';
      await f.open(t, '/review?code=4234567890');
      expect(
        _underProtection(find.textContaining('Review body')),
        findsOneWidget,
      );
      expect(_underProtection(find.textContaining('4/5')), findsNWidgets(5));
      expect(find.textContaining('4/5'), findsNWidgets(5));
      expect(find.byType(ShErrorCard), findsOneWidget);
      expect(_underProtection(find.byType(ShErrorCard)), findsNothing);
      expect(_underProtection(find.byType(SliverAppBar)), findsNothing);
      expect(
        _underProtection(find.byTooltip(_text(t, 'academic.review.reply'))),
        findsNothing,
      );
      f.failed = null;
      await _tap(t, find.text(_text(t, 'common.retry')));
      expect(
        _underProtection(find.textContaining('Reply body')),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'post aliases are explicit, unavailable commenters are not anonymous',
    (t) async {
      final f = _Content();
      await f.open(t, '/post?code=3234567890');
      expect(
        find.textContaining(
          _text(t, 'community.anonymousLabel', {'label': 'anon42'}),
        ),
        findsOneWidget,
      );
      expect(
        find.text(_text(t, 'academic.author.unavailable')),
        findsOneWidget,
      );
      expect(_protected, findsNothing);
    },
  );

  testWidgets('resource metadata and download stay outside protected content', (
    t,
  ) async {
    final f = _Content();
    await f.open(t, '/resource?code=5234567890');
    expect(find.text('Notes'), findsOneWidget);
    expect(find.text('notes.txt'), findsOneWidget);
    expect(find.text(_text(t, 'resources.download')), findsOneWidget);
    expect(find.byType(ScopedPreview), findsNothing);
    expect(_protected, findsNothing);
  });

  testWidgets(
    'course errors stay outside successful content and denied content disappears',
    (t) async {
      final f = _Content()..failed = '/offerings';
      await f.open(t, _subject);
      expect(find.byType(ShErrorCard), findsOneWidget);
      expect(_underProtection(find.byType(ShErrorCard)), findsNothing);
      expect(
        _underProtection(find.text(_text(t, 'schedule.addCourse'))),
        findsNothing,
      );
      f.errorStatus = 403;
      await _tap(t, find.text(_text(t, 'common.retry')));
      expect(_protected, findsNothing);
      expect(find.textContaining('Linear Algebra'), findsNothing);
      expect(f.requests('/offerings'), hasLength(2));
    },
  );

  testWidgets('new review takes the selected URI school', (t) async {
    final f = _Content();
    await f.open(t, '/editor?school=west&kind=course&id=new-target');
    expect(
      f
          .requests('/west/reviews/composer')
          .single
          .uri
          .queryParameters['target_id'],
      'new-target',
    );
    expect(
      find.text(_text(t, 'academic.editor.heading.course')),
      findsOneWidget,
    );
    expect(find.byType(ShErrorCard), findsNothing);
  });
  testWidgets(
    'draft school, target and revision override conflicting query fields',
    (t) async {
      final f = _Content();
      await f.open(t, '/drafts?tab=drafts');
      expect(find.textContaining('WEST University'), findsOneWidget);
      expect(find.textContaining(f.target), findsOneWidget);
      unawaited(f.router(t).push<void>(_editor));
      await t.pumpAndSettle();
      expect(find.textContaining('WEST University'), findsOneWidget);
      expect(find.textContaining(f.target), findsOneWidget);
      expect(find.text('Saved writing'), findsOneWidget);
      final composer = f.requests('/reviews/composer').single;
      expect(composer.uri.path, endsWith('/west/reviews/composer'));
      expect(composer.uri.queryParameters, {
        'target_id': 'west-target',
        'target_kind': 'course',
      });
      await _tap(t, find.text(_text(t, 'academic.editor.publish')));
      final patch = f
          .requests('/review-drafts/saved')
          .singleWhere((r) => r.method == 'PATCH');
      expect(patch.data['expected_revision'], 2);
      expect(patch.data['payload']['term_id'], 'term');
      expect(
        f
            .requests('/review-drafts/saved/publish')
            .single
            .data['expected_revision'],
        3,
      );
      expect(
        f.calls.where(
          (r) => r.method == 'POST' && r.uri.path.contains('/east/'),
        ),
        isEmpty,
      );
    },
  );

  for (final kind in ['mentor', 'reply']) {
    testWidgets(
      'read-only target context for a $kind draft never becomes a course form',
      (t) async {
        final f = _Content()..draftKind = kind;
        await f.open(t, '/editor?school=east&kind=course&id=wrong&draft=saved');
        expect(find.textContaining(f.target), findsOneWidget);
        expect(
          find.text(_text(t, 'academic.editor.heading.$kind')),
          findsOneWidget,
        );
        expect(find.text(_text(t, 'academic.editor.term')), findsNothing);
        expect(
          f
              .requests('/reviews/composer')
              .where((r) => r.uri.path.contains('/east/')),
          isEmpty,
        );
      },
    );
  }

  testWidgets('an unresolved draft stays readable without composer or writes', (
    t,
  ) async {
    final f = _Content()..target = '';
    await f.open(t, '/editor?school=east&kind=course&id=wrong&draft=saved');
    expect(find.textContaining('Saved writing'), findsOneWidget);
    expect(
      find.textContaining(_text(t, 'academic.draft.targetUnavailable')),
      findsOneWidget,
    );
    expect(find.byType(TextFormField), findsNothing);
    expect(find.text(_text(t, 'academic.editor.publish')), findsNothing);
    expect(f.requests('/reviews/composer'), isEmpty);
    expect(
      f.calls.where(
        (r) => r.method != 'GET' && !r.path.endsWith('/tokens/refresh'),
      ),
      isEmpty,
    );
  });

  testWidgets('losing the draft target on save blocks the publish step', (
    t,
  ) async {
    final f = _Content()..revokeOnSave = true;
    await f.open(t, '/editor?school=east&kind=course&id=wrong&draft=saved');
    await _tap(t, find.text(_text(t, 'academic.editor.publish')));
    expect(
      f.requests('/review-drafts/saved').where((r) => r.method == 'PATCH'),
      hasLength(1),
    );
    expect(f.requests('/review-drafts/saved/publish'), isEmpty);
    expect(
      find.textContaining(_text(t, 'academic.draft.targetUnavailable')),
      findsOneWidget,
    );
  });

  for (final (locale, mon, sun) in [
    (_en, 'Mon', 'Sun'),
    (const Locale('fr', 'FR'), 'lun.', 'dim.'),
  ]) {
    testWidgets('ISO day filters in $locale keep the school clock', (t) async {
      final f = _Content();
      await f.open(t, '/schedule', locale: locale);
      expect(find.textContaining('Asia/Shanghai'), findsNothing);
      expect(find.textContaining('08:10'), findsOneWidget);
      expect(find.text('Lesson 7'), findsOneWidget);
      await _tap(t, find.text(mon));
      expect(find.text('Lesson 7'), findsNothing);
      expect(find.text('Lesson 1'), findsOneWidget);
      await _tap(t, find.text(sun));
      expect(find.text('Lesson 7'), findsOneWidget);
      expect(find.text('Lesson 1'), findsNothing);
      await _tap(t, find.text(_text(t, 'schedule.allDays')));
      expect(find.text('Lesson 1'), findsOneWidget);
      expect(find.text('Lesson 7'), findsOneWidget);
      expect(f.requests('/me/schedule'), hasLength(1));
    });
  }

  testWidgets('failed schedule never presents empty or add controls', (
    t,
  ) async {
    final f = _Content()
      ..failed = '/me/schedule'
      ..errorStatus = 403;
    await f.open(t, '/schedule');
    for (final key in [
      'schedule.empty',
      'schedule.noTimetable',
      'schedule.addCourse',
    ]) {
      expect(find.text(_text(t, key)), findsNothing);
    }
    expect(f.requests('/me/schedule'), hasLength(1));
  });

  testWidgets(
    'switching from reviews locates the existing offering without loading a second copy',
    (t) async {
      final f = _Content();
      await f.open(t, _subject);
      await _tap(t, find.text(_text(t, 'study.reviews')));
      expect(
        _underProtection(find.textContaining('Review body')),
        findsNothing,
      );
      await t.drag(find.byType(CustomScrollView), const Offset(0, -400));
      await t.pumpAndSettle();
      expect(find.textContaining('Review body'), findsNWidgets(2));
      expect(
        _underProtection(find.textContaining('Review body')),
        findsNothing,
      );
      await _tap(t, find.text(_text(t, 'schedule.addCourse')));
      expect(find.text('Spring').hitTestable(), findsOneWidget);
      expect(f.requests('/offerings'), hasLength(1));
      expect(f.requests('/enrollments'), hasLength(1));
      expect(f.requests('/visit'), hasLength(1));
    },
  );

  testWidgets(
    'a failed download ticket keeps the file visible without reading bytes',
    (t) async {
      final f = _Content()..failed = '/download-ticket';
      await f.open(t, '/resource?code=5234567890');
      await _tap(t, find.text(_text(t, 'resources.download')));
      expect(find.byType(SnackBar), findsOneWidget);
      expect(find.text('notes.txt'), findsOneWidget);
      expect(_protected, findsNothing);
      expect(f.requests('/download-ticket'), hasLength(1));
      expect(f.requests('/download'), isEmpty);
    },
  );

  for (final status in [403, 404]) {
    testWidgets(
      'composer $status never retries or exposes an actionable draft',
      (t) async {
        final f = _Content()
          ..failed = '/reviews/composer'
          ..errorStatus = status;
        await f.open(t, _editor);
        expect(f.requests('/west/reviews/composer'), hasLength(1));
        expect(find.byType(TextFormField), findsNothing);
        expect(find.text(_text(t, 'academic.editor.publish')), findsNothing);
        expect(
          find.textContaining('Saved writing'),
          status == 404 ? findsOneWidget : findsNothing,
        );
        if (status == 404) {
          expect(
            find.textContaining(_text(t, 'academic.draft.targetUnavailable')),
            findsOneWidget,
          );
        }
      },
    );
  }

  testWidgets(
    'changing a term loads only its schedule and keeps the selected weekday',
    (t) async {
      final f = _Content()..extraTerm = true;
      await f.open(t, '/schedule');
      await _tap(t, find.text('Sun'));
      await _tap(t, find.text('Fall'));
      expect(find.text('Lesson 7'), findsOneWidget);
      expect(find.text('Lesson 1'), findsNothing);
      expect(
        f.requests('/me/schedule').map((o) => o.uri.queryParameters['term_id']),
        ['term', 'fall'],
      );
    },
  );

  testWidgets(
    'the separate homepage route does not opt into subject protection',
    (t) async {
      final f = _Content();
      await f.open(t, '/teacherHomepage?school=west&id=teacher');
      expect(find.text('Teacher profile'), findsOneWidget);
      expect(_protected, findsNothing);
    },
  );

  testWidgets(
    'a language change preserves the term and ISO weekday without fetching again',
    (t) async {
      final f = _Content()..extraTerm = true;
      await f.open(t, '/schedule');
      await _tap(t, find.text('Fall'));
      await _tap(t, find.text('Sun'));
      f.session.language(const Locale('fr', 'FR'));
      await t.pumpAndSettle();
      expect(find.text('dim.'), findsOneWidget);
      expect(find.text('Lesson 7'), findsOneWidget);
      expect(find.text('Lesson 1'), findsNothing);
      expect(f.requests('/me/schedule'), hasLength(2));
    },
  );

  testWidgets(
    'a denied enrollment clears the open add form and never replays',
    (t) async {
      final f = _Content()
        ..failed = '/enrollments'
        ..errorStatus = 403;
      await f.open(t, '/schedule');
      await _tap(t, find.text(_text(t, 'schedule.addCourse')));
      await _tap(t, find.text(_text(t, 'schedule.enroll')).first);
      expect(f.requests('/enrollments'), hasLength(1));
      expect(find.text(_text(t, 'schedule.addCourse')), findsNothing);
      expect(find.text(_text(t, 'schedule.searchCourse')), findsNothing);
      expect(find.text(_text(t, 'schedule.enroll')), findsNothing);
    },
  );

  testWidgets(
    'only the enrolled section is marked and manual removal refreshes home',
    (t) async {
      final f = _Content()
        ..hasClass = true
        ..enrolled = true
        ..enrolledClass = 'class-B';
      await f.open(t, _subject);
      final before = f.session.homeRefresh.value;
      expect(
        find.text(_text(t, 'academic.offerings.inSchedule')),
        findsNothing,
      );
      await _tap(
        t,
        find.text(_text(t, 'academic.offerings.addToSchedule')).last,
      );
      expect(f.session.homeRefresh.value, before + 1);
      expect(
        find.text(_text(t, 'academic.offerings.inSchedule')),
        findsOneWidget,
      );
      await _tap(
        t,
        find.text(_text(t, 'academic.offerings.removeFromSchedule')),
      );
      expect(f.requests('/enrollments/entry').single.method, 'DELETE');
      expect(f.session.homeRefresh.value, before + 2);
      expect(
        find.text(_text(t, 'academic.offerings.addToSchedule')).last,
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'an offering with a class keeps its class and instructors on enrollment',
    (t) async {
      final f = _Content()..hasClass = true;
      await f.open(t, _subject);
      await _tap(
        t,
        find.text(_text(t, 'academic.offerings.addToSchedule')).last,
      );
      final request = f
          .requests('/enrollments')
          .singleWhere((o) => o.method == 'POST');
      expect(request.data['class_id'], 'class-A');
      expect(request.data['teacher_ids'], ['teacher']);
      expect(f.requests('/offerings'), hasLength(2));
    },
  );
  group('reading and editor goldens', () {
    setUpAll(loadGoldenFonts);
    for (final locale in dictionaries.keys) {
      testWidgets(
        'E10-059 320dp 150% details and keyboard-safe editor ${locale.toLanguageTag()}',
        (t) async {
          viewport(t, const Size(320, 760), 1.5);
          final f = _Content();
          await f.open(t, _subject, locale: locale);
          for (final path in [
            _subject,
            '/resource?school=east&code=5234567890',
            '/profile',
            _editor,
          ]) {
            if (path != _subject) {
              f.router(t).go(path);
              await t.pumpAndSettle();
            }
            expect(find.byType(ShErrorCard), findsNothing, reason: path);
            expect(t.takeException(), isNull, reason: path);
          }
          t.view.viewInsets = const FakeViewPadding(bottom: 320);
          addTearDown(t.view.resetViewInsets);
          await t.pumpAndSettle();
          final publish = find.text(_text(t, 'academic.editor.publish'));
          await t.ensureVisible(publish);
          await t.pumpAndSettle();
          expect(publish.hitTestable(), findsOneWidget);
          expect(t.getBottomRight(publish).dy, lessThanOrEqualTo(440));
          expect(t.takeException(), isNull);
        },
      );
    }
  });
}
