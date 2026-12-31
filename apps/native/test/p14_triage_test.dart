import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/moderation/triage.dart';

import 'transport.dart';

const _spec = KindSpec(
  actions: ['approve', 'reject', 'hide', 'remove'],
  batchActions: [],
  kind: 'group_report',
  module: 'groups',
  proposalMode: KindSpecProposalMode.none,
  quickApprove: 'reject',
  quickHide: 'hide',
  quickReject: 'hide',
);
final _wikiSpec = {
  ..._spec.toJson(),
  'kind': 'wiki_report',
  'module': 'wiki',
  'batch_actions': <String>[],
};
const _task = {
  'id': 'task',
  'target_id': 'target',
  'group_id': '*',
  'revision': 1,
  'target_revision': 1,
  'school': 'east',
  'campus': 'north',
  'module': 'groups',
  'state': 'waiting',
  'content_kind': 'group_report',
  'ticket_no': 'T-014',
  'reason': 'Repeated invitations',
  'decision_action': '',
  'decision_reason': '',
  'category': 'spam',
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-01T00:00:00Z',
};
const _preview = {
  'title': 'Study circle',
  'state': 'published',
  'short_code': 'G014',
  'body': 'auth.username',
  'fields': [
    {'key': 'kind', 'value': 'study'},
    {'key': 'join_mode', 'value': 'open'},
    {'key': 'visibility', 'value': 'school'},
    {'key': 'tags', 'value': 'open, study · {name}'},
  ],
};

const _locale = Locale('en', 'US');
const _labels = {
  'quick.scope': 'Scope',
  'quick.taskKind.group_report': 'Group report',
  'quick.originalCategory': 'Original category',
  'quick.targetCode': 'Target code',
  'quick.ticketNo': 'Ticket',
  'quick.clearCategory': 'Clear category',
  'quick.fields.groups.kind': 'Group type',
  'quick.fields.groups.join_mode': 'Join mode',
  'quick.fields.groups.visibility': 'Visibility',
  'quick.fields.groups.tags': 'Tags',
};
String _label(String key) => dictionaries[_locale]![key] ?? _labels[key]!;

Future<void> _mount(WidgetTester tester) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = const Size(320, 720);
  tester.platformDispatcher.textScaleFactorTestValue = 1.25;
  addTearDown(() {
    tester.view.resetDevicePixelRatio();
    tester.view.resetPhysicalSize();
    tester.view.resetViewInsets();
    tester.platformDispatcher.clearTextScaleFactorTestValue();
  });
  final session = controller(
    Transport((o) {
      final path = o.uri.path;
      if (path.endsWith('/session')) {
        return response(
          principal(
            grants: [
              const Grant(
                permission: 'moderation.decide',
                school: 'east',
                campus: 'north',
                module: 'groups',
              ),
            ],
          ),
        );
      }
      if (path.endsWith('/summary')) {
        return response({
          'waiting': 1,
          'decided': 0,
          'failed': 0,
          'by_category': <String, int>{},
          'kinds': [_spec, _wikiSpec],
          'modules': ['groups'],
        });
      }
      if (path.endsWith('/tasks')) {
        return response({
          'items': [_task],
        });
      }
      if (path.endsWith('/tasks/task')) {
        return response({..._task, 'preview': _preview});
      }
      fail('Unexpected request: $path');
    }),
  );
  session.http.access = 'test';
  session.http.changeSchool('east');
  await tester.runAsync(session.recheck);
  session.capabilities = ['moderation'];
  await tester.pumpWidget(
    AppScope(
      session: session,
      child: MaterialApp(
        locale: _locale,
        supportedLocales: dictionaries.keys,
        localizationsDelegates: const [
          StuHelperLocalizationsDelegate(
            extraBundles: [
              {'en-US': _labels},
            ],
          ),
          ...GlobalMaterialLocalizations.delegates,
        ],
        home: const ModerationTriageScreen(),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  test('KindSpec decodes an empty batch action list', () {
    expect(KindSpec.fromJson(_wikiSpec).batchActions, isEmpty);
  });

  testWidgets(
    'E10-010 H03-001 empty batch actions, case facts, localized group fields and unchanged evidence',
    (tester) async {
      await _mount(tester);
      expect(find.text('Study circle'), findsOneWidget);
      for (final value in [
        'T-014',
        'G014',
        'east · north',
        'Repeated invitations',
        'auth.username',
        'open, study · {name}',
        for (final key in _labels.keys.where(
          (key) => key != 'quick.clearCategory',
        ))
          _label(key),
        for (final key in [
          'quick.modules.groups',
          'violation.categories.spam.name',
          'groups.kinds.study',
          'groups.joinModes.open',
          'groups.visibilities.school',
        ])
          _label(key),
      ]) {
        expect(find.textContaining(value), findsWidgets, reason: value);
      }
      expect(find.textContaining('join_mode'), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'decision requires an explicit category and a nonblank reason; clearing restores the hint',
    (tester) async {
      await _mount(tester);
      Future<void> tap(Finder f) async {
        await tester.ensureVisible(f);
        await tester.pumpAndSettle();
        await tester.tap(f);
        await tester.pumpAndSettle();
      }

      final picker = find.byType(Choice<ViolationCategory>);
      ViolationCategory? current() =>
          tester.widget<Choice<ViolationCategory>>(picker).value;
      bool enabled() =>
          tester.widget<FilledButton>(find.byType(FilledButton)).onPressed !=
          null;
      final hide = find.widgetWithText(TextButton, _label('quick.hide'));
      await tap(hide);
      expect(current(), isNull);
      expect(find.text(_label('violation.required')), findsOneWidget);
      await tap(picker);
      await tap(find.text(_label('violation.categories.fraud.name')).last);
      expect(current(), ViolationCategory.fraud);
      final reason = find.byType(TextFormField).last;
      await tester.enterText(reason, '   ');
      await tester.pumpAndSettle();
      expect(enabled(), isFalse);
      await tester.enterText(reason, 'Reviewed');
      tester.view.viewInsets = const FakeViewPadding(bottom: 280);
      await tester.pumpAndSettle();
      await tester.ensureVisible(reason);
      await tester.pumpAndSettle();
      expect(tester.getBottomLeft(reason).dy, lessThanOrEqualTo(440));
      tester.view.resetViewInsets();
      await tester.pumpAndSettle();
      expect(enabled(), isTrue);
      await tap(find.text(_label('quick.clearCategory')));
      expect(current(), isNull);
      expect(enabled(), isFalse);
      await tap(find.widgetWithText(TextButton, _label('quick.reject')));
      expect(picker, findsNothing);
      expect(enabled(), isTrue);
      await tap(hide);
      expect(current(), isNull);
      expect(enabled(), isFalse);
      expect(tester.takeException(), isNull);
    },
  );
}
