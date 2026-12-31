import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/catalog/rating_radar.dart';

import 'academic_parity_test.dart' show AcademicFixture, scores, tap, tr;
import 'journeys_test.dart' as journeys show mount;
import 'transport.dart';

class _RadarFixture extends AcademicFixture {
  @override
  ResponseBody handle(RequestOptions o) {
    if (o.uri.path.endsWith('/reviews/summary') &&
        o.uri.queryParameters['target_kind'] == 'course') {
      calls.add(o);
      final id = o.uri.queryParameters['target_id'];
      return response({
        'target_id': id,
        'target_kind': 'course',
        'review_count': 3,
        'rated_count': id == 'course-2' ? 1 : 3,
        'recommendation': id == 'course-2' ? 'unrated' : 'recommended',
        'averages': {...scores, 'quality': 2.125},
        'assessment_methods': <String, int>{},
        'terms': <Object>[],
        'distribution': {
          for (final key in scores.keys) key: [1, 1, 1, 0, 0],
        },
      });
    }
    if (!o.uri.path.endsWith('/reviews/summaries') ||
        o.uri.queryParameters['target_kind'] != 'course') {
      return super.handle(o);
    }
    calls.add(o);
    return response({
      'items': [
        for (final id in o.uri.queryParameters['ids']!.split(',').reversed)
          {
            'target_id': id,
            'target_kind': 'course',
            'review_count': 12,
            'rated_count': id == 'course-2' ? 1 : 10,
            'recommendation': id == 'course-2' ? 'unrated' : 'recommended',
            'averages': scores,
            'assessment_methods': <String, int>{},
            'distribution': {
              for (final key in scores.keys) key: [2, 2, 2, 2, 2],
            },
            'terms': [
              if (id != 'course-1')
                {
                  'term_id': 'term',
                  'term_name': 'Spring',
                  'review_count': 3,
                  'averages': {...scores, 'quality': 2.125},
                },
            ],
          },
      ],
    });
  }
}

List<RadarSeries> _series(WidgetTester t) =>
    t.widget<RatingRadar>(find.byType(RatingRadar)).series;

void main() {
  testWidgets(
    'radar handles empty, incomplete and over-palette series and compares drawn values',
    (t) async {
      final s = controller(
        Transport((o) => throw StateError('Unexpected read')),
      );
      List<RadarSeries> series = const [];
      late StateSetter update;
      await journeys.mount(
        t,
        s,
        'test',
        view: (_) => StatefulBuilder(
          builder: (_, set) {
            update = set;
            return RatingRadar(series);
          },
        ),
      );
      final chart = find.descendant(
        of: find.byType(RatingRadar),
        matching: find.byType(CustomPaint),
      );
      expect(chart, findsNothing);
      Future<CustomPainter> render(Map<String, num> scores) async {
        update(
          () => series = [
            for (var i = 0; i < 6; i++)
              (label: 'Series $i', values: {...scores}),
          ],
        );
        await t.pump();
        return t.widget<CustomPaint>(chart).painter!;
      }

      final first = await render({
        'quality': double.nan,
        'grading': 7,
        'difficulty': -2,
      });
      expect(find.text('Series 5'), findsOneWidget);
      final normalized = await render({
        'quality': 0,
        'grading': 5,
        'difficulty': 0,
      });
      expect(normalized.shouldRepaint(first), isFalse);
      final changed = await render({
        'quality': 3,
        'grading': 5,
        'difficulty': 0,
      });
      expect(changed.shouldRepaint(normalized), isTrue);
    },
  );

  testWidgets(
    'subject radar shows only five bands and follows the server verdict',
    (t) async {
      final f = _RadarFixture();
      await f.open(t, '/subject?kind=teacher&school=east&code=2234567890');
      await t.drag(find.byType(CustomScrollView), const Offset(0, -430));
      await t.pumpAndSettle();
      expect(_series(t).single.values.values, [4, 4, 2, 3, 4]);
      expect(find.textContaining('1.65'), findsNothing);
      t
          .widget<CustomScrollView>(find.byType(CustomScrollView))
          .controller!
          .jumpTo(0);
      await t.pumpAndSettle();
      await tap(t, find.text(tr(t, 'compare.open')));
      expect(
        f.requests('/west/reviews/summaries').single.uri.queryParameters['ids'],
        'teacher',
      );
      expect(_series(t).single.label, 'A. Lin');
      expect(find.byType(DataTable), findsOneWidget);
    },
  );

  testWidgets(
    'cross-page choices, precision, term gaps and verdicts share one projection',
    (t) async {
      final f = _RadarFixture();
      await f.open(t, '/compare?school=east&id=course-2');
      expect(find.byType(RatingRadar), findsNothing);
      for (final id in ['course-0', 'course-1']) {
        f.router(t).go('/compare?school=east&id=$id');
        await t.pumpAndSettle();
      }
      expect(
        f.requests('/east/reviews/summaries').last.uri.queryParameters['ids'],
        'course-2,course-0,course-1',
      );
      expect(_series(t).map((s) => s.label), [
        'Linear Algebra',
        'Discrete Mathematics',
      ]);
      expect(find.text('—'), findsNWidgets(5));
      final reads = f.calls.length;
      await tap(t, find.text(tr(t, 'compare.tableTitle')));
      expect(_series(t).first.values, scores);
      expect(find.text('1.65'), findsNWidgets(2));
      expect(find.text('3.75'), findsNWidgets(2));
      expect(
        t
            .widgetList<Text>(find.text('3.75'))
            .map((text) => text.semanticsLabel),
        contains(
          'Linear Algebra · ${tr(t, 'academic.dimensions.quality')} · 3.75',
        ),
      );
      await tap(t, find.text(tr(t, 'compare.rangeAll')));
      await tap(t, find.text('Spring').last);
      expect(_series(t).single.values['quality'], 2.125);
      expect(find.text('2.13'), findsOneWidget);
      expect(find.text('—'), findsNWidgets(10));
      expect(f.calls, hasLength(reads + 2));
      expect(
        f.calls
            .skip(reads)
            .every((r) => r.uri.queryParameters['term_id'] == 'term'),
        isTrue,
      );
      await tap(t, find.text(tr(t, 'compare.clear')));
      f.router(t).go('/compare?school=east');
      await t.pumpAndSettle();
      expect(find.byType(DataTable), findsNothing);
    },
  );

  testWidgets(
    'school, kind and invalidated authorization isolate the tray on narrow RTL screens',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 800);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      final f = _RadarFixture();
      await f.mount(t, locale: const Locale('ar', 'EG'), mode: ThemeMode.dark);
      Future<void> open(String query) async {
        f.router(t).go('/compare?$query');
        await t.pumpAndSettle();
      }

      await open('school=east&id=course-0');
      expect(_series(t), hasLength(1));
      expect(
        Directionality.of(t.element(find.byType(RatingRadar))),
        TextDirection.rtl,
      );
      await open('school=west');
      expect(find.byType(DataTable), findsNothing);
      await open('school=east&kind=teacher');
      expect(find.byType(DataTable), findsNothing);
      await open('school=east');
      expect(_series(t), hasLength(1));
      f.session.http.invalidateAuthorization();
      await t.pumpAndSettle();
      expect(find.byType(DataTable), findsNothing);
      await open('school=east&id=course-1');
      expect(_series(t).single.label, 'Discrete Mathematics');
      await f.session.chooseSchool('west');
      await t.pumpAndSettle();
      await open('school=east');
      expect(find.byType(DataTable), findsNothing);
      expect(t.takeException(), isNull);
    },
  );

  testWidgets(
    'four-entry limit survives navigation but not logout and re-login',
    (t) async {
      final f = _RadarFixture();
      await f.open(t, '/compare?school=east&id=course-0');
      for (final i in [1, 2, 3, 4]) {
        f.router(t).go('/compare?school=east&id=course-$i');
        await t.pumpAndSettle();
      }
      expect(
        f.requests('/east/reviews/summaries').last.uri.queryParameters['ids'],
        'course-0,course-1,course-2,course-3',
      );
      expect(find.byType(InputChip), findsNWidgets(4));
      final logout = f.session.logout();
      await t.pumpAndSettle();
      await logout;
      final login = f.session.local('one', 'example');
      await t.pumpAndSettle();
      await login;
      f.router(t).go('/compare?school=east');
      await t.pumpAndSettle();
      expect(find.byType(InputChip), findsNothing);
      expect(find.byType(DataTable), findsNothing);
    },
  );
}
