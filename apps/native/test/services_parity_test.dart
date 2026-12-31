import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/moderation/rules.dart';
import 'package:stuhelper_native/features/moderation/triage.dart';
import 'package:stuhelper_native/features/notifications/inbox.dart';

import 'mobile_fixture.dart';
import 'transport.dart';

String label(String key) => dictionaries[const Locale('en', 'US')]![key] ?? key;
Future<void> tap(WidgetTester t, Finder finder) async {
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  await t.tap(finder);
  await t.pumpAndSettle();
}

class _Services extends MobileFixture {
  _Services({super.moderator, super.closing});
  bool conflict = false, openTicket = false;
  bool preferenceFailure = false;
  int revision = 5;
  Iterable<RequestOptions> requests(String suffix) =>
      calls.where((r) => r.uri.path.endsWith(suffix));
  @override
  ResponseBody handle(RequestOptions o) {
    final path = o.uri.path;
    ResponseBody reply(Object? result, {int status = 200}) {
      calls.add(o);
      return response(result, status: status);
    }

    if (path.endsWith('/favorites/folders')) {
      return reply({
        'items': [
          for (final (i, name) in ['', 'Saved papers'].indexed)
            {
              'id': 'f$i',
              'is_default': i == 0,
              'name': name,
              'revision': i + 1,
              'sort_order': i,
            },
        ],
      });
    }
    if (path.endsWith('/favorites/targets/remove')) {
      return reply({'affected': 1});
    }
    if (path.endsWith('/favorites/targets/set')) {
      return reply({
        'available': true,
        'folder_id': o.data['folder_id'],
        'id': 'item-0',
        'revision': 2,
        'school_slug': 'east',
        'target_code': '1234567890',
        'target_id': 'course-0',
        'target_kind': 'course',
        'title_snapshot': 'Linear Algebra',
      });
    }
    if (path.endsWith('/notifications/preferences')) {
      if (preferenceFailure) return reply({'code': 'internal'}, status: 500);
      if (conflict && o.method == 'PUT') {
        revision++;
        return reply({'code': 'conflict'}, status: 409);
      }
      return reply({
        'revision': revision,
        'reply_enabled': false,
        'like_enabled': true,
      });
    }
    if (path.endsWith('/feedback/tickets/$sampleId/messages')) {
      return reply({'code': 'conflict'}, status: 409);
    }
    if (path.endsWith('/feedback/tickets') ||
        path.endsWith('/feedback/tickets/$sampleId')) {
      if (path.contains('/me/') && !path.endsWith(sampleId)) {
        return reply({'items': <Object>[]});
      }
      return reply({
        'category': 'suggestion',
        'subject': 'Submitted ticket',
        'created_at': sampleTime,
        'received_at': sampleTime,
        'updated_at': sampleTime,
        'id': sampleId,
        'state': openTicket ? 'processing' : 'resolved',
        'messages': <Object>[],
        'ticket_no': 'T-1',
        'revision': 1,
        'source': 'web',
      });
    }
    return super.handle(o);
  }
}

const _wiki =
    '/feedback?category=suggestion&wikiSchool=west&wikiCode=1023456789&wikiVersion=42';

void main() {
  for (final reply in [true, false]) {
    testWidgets(
      'H03-004 E10-003 E10-001 feedback preserves input on picker, back, barrier and 409 reply=$reply',
      (t) async {
        final picker = PendingPicker();
        final f = _Services()
          ..openTicket = true
          ..picker = picker;
        await f.mount(t);
        f.router(t).go(reply ? '/feedbackDetail?id=$sampleId' : '/feedback');
        await t.pumpAndSettle();
        await tap(
          t,
          find.text(label(reply ? 'feedback.sendReply' : 'feedback.newTicket')),
        );
        await t.enterText(find.byType(TextFormField).last, 'Unsent text');
        await t.pump();
        if (reply) {
          await t.tapAt(const Offset(2, 2));
        } else {
          await t.binding.handlePopRoute();
        }
        await t.pumpAndSettle();
        expect(find.text(label('common.leaveUnsaved')), findsOneWidget);
        await tap(t, find.text(label('common.cancel')));
        expect(find.text('Unsent text'), findsOneWidget);
        if (reply) {
          await tap(t, find.text(label('common.submit')));
          expect(find.text(label('error.conflict')), findsOneWidget);
          expect(find.text('Unsent text'), findsOneWidget);
          expect(
            t
                .widget<Run>(find.widgetWithText(Run, label('common.submit')))
                .action,
            isNull,
          );
        } else {
          final button = find.textContaining(label('feedback.addAttachment'));
          await t.ensureVisible(button);
          await t.pumpAndSettle();
          await t.tap(button);
          await t.pump();
          expect(picker.requestedImage, isFalse);
          f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
          await t.pump();
          picker.result.complete(null);
          f.session.didChangeAppLifecycleState(AppLifecycleState.resumed);
          await t.pumpAndSettle();
          expect(find.text('Unsent text'), findsOneWidget);
        }
      },
    );
  }

  testWidgets(
    'inbox refreshes cached totals on open and follows later summary changes',
    (t) async {
      final f = _Services();
      await f.mount(t);
      expect(f.session.unreadSummary.value?.count, 3);
      f.unread = 6;
      f.router(t).go('/notifications?unread_only=true');
      await t.pumpAndSettle();
      expect(f.requests('/unread-count'), hasLength(2));
      expect(f.session.unreadCount.value, 6);
      expect(
        find.text("${label('notifications.boxes.all')} · 6"),
        findsOneWidget,
      );
      f.unread = 9;
      final update = f.session.refreshUnread();
      await t.pumpAndSettle();
      await update;
      expect(
        find.text("${label('notifications.boxes.all')} · 9"),
        findsOneWidget,
      );
      expect(f.session.unreadSummary.value?.byBox.interaction, 9);
    },
  );

  testWidgets(
    'favorites support all folders, explicit search, sort, type and single removal',
    (t) async {
      final f = _Services();
      await f.mount(t);
      f.router(t).go('/favorites');
      await t.pumpAndSettle();
      Map<String, String> filters() =>
          f.requests('/favorites/items').last.uri.queryParameters;
      expect(filters().containsKey('folder_id'), isFalse);
      await tap(t, find.text('Saved papers'));
      await tap(
        t,
        find.descendant(
          of: find.byType(ShPillBar),
          matching: find.text(label('search.kinds.course')),
        ),
      );
      await t.enterText(find.byType(TextFormField), ' Linear ');
      await t.testTextInput.receiveAction(TextInputAction.search);
      await t.pumpAndSettle();
      await tap(t, find.byType(Choice<ListFavoriteItemsSort>));
      await tap(t, find.text(label('resources.name')).last);
      expect(filters(), containsPair('kind', 'course'));
      expect(filters(), containsPair('q', 'Linear'));
      expect(filters(), containsPair('folder_id', 'f1'));
      expect(filters(), containsPair('sort', 'name'));
      await tap(t, find.text(label('favorites.remove')).first);
      await tap(t, find.text(label('common.confirm')));
      expect(f.requests('/targets/remove').single.data, {
        'target_kind': 'course',
        'target_id': 'course-0',
      });
      expect(filters()['folder_id'], 'f1');
    },
  );

  testWidgets(
    'school resolution preserves a folder sheet and its pending move',
    (t) async {
      final f = _Services();
      await f.mount(t);
      f.router(t).go('/favorites');
      await t.pumpAndSettle();
      await tap(t, find.text(label('favorites.move')).first);
      final destination = find.descendant(
        of: find.byType(BottomSheet),
        matching: find.text('Saved papers'),
      );
      expect(destination, findsOneWidget);
      f.session.http.changeSchool('west');
      await t.pumpAndSettle();
      expect(destination, findsOneWidget);
      await tap(t, destination);
      expect(f.requests('/targets/set').single.data, {
        'target_kind': 'course',
        'target_id': 'course-0',
        'folder_id': 'f1',
      });
      expect(find.byType(BottomSheet), findsNothing);
    },
  );

  testWidgets(
    'notification preferences are independent of the inbox and cannot clear filters on conflict',
    (t) async {
      final f = _Services()..preferenceFailure = true;
      await f.mount(t);
      f
          .router(t)
          .go('/notifications?tab=preferences&box=system&unread_only=true');
      await t.pumpAndSettle();
      final rows = f.requests('/notifications');
      expect(rows.last.uri.queryParameters, containsPair('box', 'system'));
      expect(
        rows.last.uri.queryParameters,
        containsPair('unread_only', 'true'),
      );
      f.preferenceFailure = false;
      await tap(t, find.text(label('common.retry')).first);
      expect(
        find.text(label('notifications.preferences.always')),
        findsOneWidget,
      );
      await tap(t, find.text(label('notifications.preferences.like_enabled')));
      f.conflict = true;
      await tap(t, find.text(label('notifications.preferences.save')));
      expect(
        find.text(label('notifications.preferences.conflict')),
        findsOneWidget,
      );
      expect(
        f.requests('/preferences').where((r) => r.method == 'PUT').single.data,
        {'expected_revision': 5, 'reply_enabled': false, 'like_enabled': false},
      );
      expect(rows.last.uri.queryParameters['box'], 'system');
      expect(rows.last.uri.queryParameters['unread_only'], 'true');
    },
  );

  testWidgets(
    'wiki feedback starts a suggestion from identifiers and opens the resulting closed thread',
    (t) async {
      final f = _Services();
      await f.mount(t);
      final router = f.router(t);
      router.go(_wiki);
      await t.pumpAndSettle();
      expect(find.byType(BottomSheet), findsOneWidget);
      final fields = t
          .widgetList<EditableText>(find.byType(EditableText))
          .toList();
      expect(fields.first.controller.text, contains('1023456789'));
      expect(fields.last.controller.text, contains('west'));
      expect(fields.last.controller.text, contains('42'));
      expect(fields.last.controller.text, isNot(contains('east')));
      await tap(t, find.text(label('common.submit')));
      expect(
        f
            .requests('/feedback/tickets')
            .where((r) => r.method == 'POST')
            .single
            .data,
        containsPair('category', 'suggestion'),
      );
      expect(router.state.uri.path, '/feedbackDetail');
      expect(find.text('Submitted ticket'), findsOneWidget);
      expect(find.text(label('feedback.sendReply')), findsNothing);
    },
  );

  testWidgets(
    'invalid wiki context does not start a ticket and empty forms cannot submit',
    (t) async {
      final f = _Services();
      await f.mount(t);
      f.router(t).go(_wiki.replaceAll('west', '../east'));
      await t.pumpAndSettle();
      expect(find.byType(BottomSheet), findsNothing);
      await tap(t, find.text(label('feedback.newTicket')));
      expect(
        t.widget<Run>(find.widgetWithText(Run, label('common.submit'))).action,
        isNull,
      );
      f.router(t).pop();
      await t.pumpAndSettle();
      expect(
        f.requests('/feedback/tickets').every((r) => r.method == 'GET'),
        isTrue,
      );
    },
  );

  testWidgets('account closure prevents a wiki suggestion from opening', (
    t,
  ) async {
    final f = _Services(closing: true);
    await f.mount(t);
    f.router(t).go(_wiki);
    await t.pumpAndSettle();
    expect(find.byType(BottomSheet), findsNothing);
    expect(find.text(label('feedback.newTicket')), findsNothing);
    expect(
      f.requests('/feedback/tickets').every((r) => r.method == 'GET'),
      isTrue,
    );
  });

  testWidgets(
    'bad short codes or source school cannot open a public projection',
    (t) async {
      final f = _Services();
      await f.mount(t);
      final c = t.element(find.byType(Scaffold).first);
      Notification row(String code, String school) => Notification.fromJson({
        'id': sampleId,
        'actor_count': 1,
        'created_at': sampleTime,
        'updated_at': sampleTime,
        'box': 'interaction',
        'kind': 'interaction',
        'source_module': 'community',
        'target_id': sampleId,
        'target_kind': 'community_comment',
        'target_code': code,
        'target_title': 'Title',
        'target_status': 'accessible',
        'title_key': 'interaction.reply',
        'read_at': null,
        'reason_code': '',
        'params': {'school': school},
      });
      expect(notificationAction(c, row('../x', 'west')), isNull);
      expect(notificationAction(c, row('1023456789', '../east')), isNull);
      expect(notificationAction(c, row('1023456789', 'west')), isNotNull);
    },
  );

  test('decision and reveal reasons respect the 500 code point contract', () {
    bool valid(String text) => validDecision(
      user: principal(admin: true),
      actions: ['approve'],
      action: 'approve',
      module: 'wiki',
      reason: text,
    );
    expect(valid('🌱' * 500), isTrue);
    expect(valid('🌱' * 501), isFalse);
  });

  testWidgets(
    'wiki menus require the actual board and never offer a direct action',
    (t) async {
      final f = _Services(moderator: true);
      await f.mount(t);
      final c = t.element(find.byType(Scaffold).first);
      final page = WikiPage.fromJson({
        'id': sampleId,
        'school': 'west',
        'campus': 'north',
        'short_code': '1234567890',
        'ai_hold': false,
        'breadcrumbs': [],
        'images': [],
        'nodes': [],
        'protection': '',
        'resolved_links': [],
        'toc': [],
        'section': {
          'id': sampleId,
          'names': <String, String>{},
          'nav_group': 'test',
          'slug': 'articles',
          'sort_order': 1,
        },
        'revision': {
          'id': sampleId,
          'origin': 'manual',
          'published_at': sampleTime,
          'slug': 'intro',
          'summary': '',
          'title': 'Article',
          'version_no': 4,
        },
      });
      final target = targetOf(page);
      final reviewer = principal(
        grants: const [
          Grant(
            permission: 'moderation.decide',
            module: 'wiki',
            school: 'west',
            campus: 'north',
            groupId: 'wiki.$sampleId',
          ),
        ],
      );
      expect(target.actions, isEmpty);
      expect(target.direct(reviewer), isFalse);
      expect(target.decide(reviewer, board: 'wiki.$sampleId'), isTrue);
      expect(target.decide(reviewer), isFalse);
      expect(
        target.decide(
          reviewer,
          board: 'wiki.01944000-0000-7000-8000-000000000002',
        ),
        isFalse,
      );
      expect(target.decide(principal(admin: true), board: 'invalid'), isFalse);
      expect(moderationMenu(c, page, () {}), isNotNull);
      f.session.capabilities = ['wiki'];
      expect(moderationMenu(c, page, () {}), isNull);
    },
  );

  testWidgets(
    'a denied inbox drops its rendered rows and manual retry restores receipt actions',
    (t) async {
      final f = _Services();
      await f.mount(t);
      f.router(t).go('/notifications');
      await t.pumpAndSettle();
      expect(find.textContaining('Campus Notes'), findsOneWidget);
      final calls = f.requests('/notifications').length;
      f.session.http.invalidateAuthorization();
      await t.pumpAndSettle();
      expect(find.textContaining('Campus Notes'), findsNothing);
      expect(f.requests('/notifications'), hasLength(calls));
      await tap(t, find.text(label('common.retry')).first);
      expect(find.textContaining('Campus Notes'), findsOneWidget);
      await tap(t, shIcon(ShIconName.ellipsis).first);
      await tap(t, find.text(label('notifications.markRead')).first);
      expect(f.requests('/read'), hasLength(1));
    },
  );

  testWidgets('pausing clears the protected feedback thread and retry state', (
    t,
  ) async {
    final f = _Services();
    await f.mount(t);
    f.router(t).go('/feedbackDetail?id=$sampleId');
    await t.pumpAndSettle();
    expect(find.text('Submitted ticket'), findsOneWidget);
    f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
    await t.pumpAndSettle();
    expect(find.text('Submitted ticket'), findsNothing);
    expect(find.text(label('common.retry')), findsNothing);
  });
}
