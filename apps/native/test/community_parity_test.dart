import 'dart:async';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'mobile_fixture.dart';
import 'transport.dart';

const code = '1234567890';
const receipt = {
  'id': 'g',
  'short_code': code,
  'state': 'pending',
  'revision': 6,
};
final english = dictionaries[const Locale('en', 'US')]!;
String label(String key) => english[key] ?? key;

class _Community extends MobileFixture {
  String role = 'owner', groupState = 'published';
  String groupName = 'Club';
  bool locked = false;
  bool mine = true;
  final writes = <RequestOptions>[];
  @override
  ResponseBody handle(RequestOptions o) {
    final path = o.uri.path;
    if (o.method != 'GET' &&
        (path.contains('/community/') || path.contains('/groups/'))) {
      writes.add(o);
      return response(receipt);
    }
    if (path.endsWith('/groups/$code') || path.endsWith('/groups')) {
      final group = {
        'id': 'g',
        'name': groupName,
        'short_code': code,
        'school': 'west',
        'kind': 'study',
        'description': 'Class',
        'visibility': 'school',
        'join_mode': 'approval',
        'tags': ['Math'],
        'member_limit': 100,
        'member_count': 3,
        'revision': 5,
        'mine': role == 'owner',
        'my_role': role,
        'state': groupState,
        'my_request_state': role.isEmpty ? 'pending' : '',
        'created_at': sampleTime,
        'updated_at': sampleTime,
      };
      if (path.endsWith('/groups')) {
        calls.add(o);
        return response({
          'items': [group],
        });
      }
      return response(group);
    }
    if (path.endsWith('/announcements')) {
      return response({
        'items': [
          {
            'id': 'n',
            'title': 'Notice',
            'body': 'Info',
            'author_id': 'u',
            'author_display_name': 'Student',
            'author_username': 'test',
            'pinned': true,
            'revision': 1,
            'created_at': sampleTime,
            'updated_at': sampleTime,
          },
        ],
      });
    }
    if (path.endsWith('/members')) {
      return response({
        'items': [
          for (final kind in ['admin', 'member'])
            {
              'user_id': kind,
              'display_name': kind,
              'username': kind,
              'avatar_url': '',
              'role': kind,
              'joined_at': sampleTime,
            },
        ],
      });
    }
    if (path.endsWith('/requests')) {
      calls.add(o);
      return response({
        'items': [
          {
            'id': 'req',
            'applicant_id': 'app',
            'display_name': 'Applicant',
            'username': 'student',
            'avatar_url': '',
            'message': 'Hello',
            'state': o.uri.queryParameters['state'] ?? 'approved',
            'created_at': sampleTime,
            'updated_at': sampleTime,
          },
        ],
      });
    }
    if (path.endsWith('/community/posts/$code')) {
      return response({
        ...receipt,
        'title': 'Book',
        'body': 'Contents',
        'mine': mine,
        'state': 'published',
        'school': 'west',
        'campus': 'main',
        'zone': 'square',
        'channel': 'market',
        'tags': ['Blue'],
        'images': <Object>[],
        'author': null,
        'anonymous': false,
        'like_count': 0,
        'comment_count': 1,
        'liked': false,
        'locked': locked,
        'pinned': false,
        'created_at': sampleTime,
        'updated_at': sampleTime,
      });
    }
    if (path.endsWith('/comments') || path.endsWith('/moderated-comments')) {
      final hidden = path.endsWith('/moderated-comments');
      calls.add(o);
      return response({
        'items': [
          {
            'id': hidden ? 'hidden' : 'child',
            'post_id': 'g',
            'school': 'west',
            'campus': 'main',
            'short_code': code,
            'author': null,
            'anonymous': false,
            'is_post_author': false,
            'mine': hidden,
            'state': hidden ? 'hidden' : 'published',
            'body': hidden ? 'Private history' : 'Child reply',
            if (!hidden) 'parent_id': 'root',
            'revision': 3,
            'created_at': sampleTime,
            'updated_at': sampleTime,
          },
        ],
      });
    }
    return super.handle(o);
  }

  Future<void> open(WidgetTester t, String route) async {
    t.view.physicalSize = const Size(600, 1700);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.resetDevicePixelRatio);
    addTearDown(t.view.resetPhysicalSize);
    await mount(t);
    unawaited(router(t).push<void>('/$route?school=west&code=$code'));
    await t.pumpAndSettle();
    expect(find.byType(ShErrorCard), findsNothing);
  }
}

Future<void> tapLabel(WidgetTester t, String key) async {
  final button = find.text(label(key)).last;
  await t.ensureVisible(button);
  await t.pumpAndSettle();
  await t.tap(button);
  await t.pumpAndSettle();
}

void main() {
  testWidgets('E10-001 E10-021 post picker and toolbar preserve text', (
    t,
  ) async {
    final picker = PendingPicker();
    final f = _Community()..picker = picker;
    await f.open(t, 'publish');
    await t.enterText(
      find.widgetWithText(TextFormField, 'Book'),
      'Local title',
    );
    await t.tap(find.textContaining(label('community.image')).last);
    await t.pump();
    expect(picker.requestedImage, isTrue);
    f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
    await t.pump();
    picker.result.complete(null);
    f.session.didChangeAppLifecycleState(AppLifecycleState.resumed);
    await t.pumpAndSettle();
    expect(find.text('Local title'), findsOneWidget);
    await t.tap(find.byTooltip('Back'));
    await t.pumpAndSettle();
    expect(find.text(label('common.leaveUnsaved')), findsOneWidget);
  });

  testWidgets(
    'group directory and member results use the shared V3 row and keep filters',
    (t) async {
      final f = _Community();
      await f.open(t, 'groups');
      final row = find.ancestor(
        of: find.text('Club'),
        matching: find.byType(ShGroupItem),
      );
      void checkRow() {
        expect(t.widget<ShGroupItem>(row).indent, 61);
        final tile = find.descendant(
          of: row,
          matching: find.byType(ShIconTile),
        );
        expect(t.widget<ShIconTile>(tile).size, 40);
        expect(
          find.descendant(of: tile, matching: shIcon(ShIconName.usersRound)),
          findsOneWidget,
        );
        expect(
          find.descendant(of: row, matching: find.text('\u20663 / 100\u2069')),
          findsOneWidget,
        );
        expect(
          find.descendant(of: row, matching: shIcon(ShIconName.chevronRight)),
          findsOneWidget,
        );
      }

      checkRow();
      expect(find.text(label('groups.new')), findsOneWidget);
      expect(find.text(label('groups.joinByInvite')), findsOneWidget);
      await t.tap(find.byType(ShFilterButton));
      await t.pumpAndSettle();
      await tapLabel(t, 'groups.kind');
      await tapLabel(t, 'groups.kinds.project');
      await tapLabel(t, 'common.applyFilters');
      expect(
        f.calls
            .lastWhere((r) => r.path.endsWith('/groups'))
            .uri
            .queryParameters['kind'],
        'project',
      );
      await tapLabel(t, 'groups.tabs.mine');
      checkRow();
      expect(
        find.ancestor(of: row, matching: find.byType(ProtectedContentScope)),
        findsOneWidget,
      );
      expect(find.byType(ShSearchField), findsNothing);
      await tapLabel(t, 'groups.tabs.directory');
      expect(t.widget<ShFilterButton>(find.byType(ShFilterButton)).count, 1);
      expect(
        find.ancestor(of: row, matching: find.byType(ProtectedContentScope)),
        findsNothing,
      );
    },
  );

  testWidgets('only the member group list is in the protected sliver', (
    t,
  ) async {
    final f = _Community();
    await f.open(t, 'groups');
    final listing = find.byType(Pages<Group>);
    final protection = find.ancestor(
      of: listing,
      matching: find.byType(ProtectedContentScope),
    );
    expect(listing, findsOneWidget);
    expect(protection, findsNothing);
    await tapLabel(t, 'groups.tabs.mine');
    expect(f.calls.where((o) => o.path.endsWith('/me/groups')), hasLength(1));
    expect(t.widget<ProtectedContentScope>(protection).sliver, isTrue);
    f.session.foreground.value = false;
    await t.pump();
    expect(listing, findsNothing);
  });

  testWidgets('my groups reloads after a background session recheck', (
    t,
  ) async {
    final f = _Community();
    await f.open(t, 'groups');
    await tapLabel(t, 'groups.tabs.mine');
    final requests = f.calls.where((o) => o.path.endsWith('/me/groups'));
    expect(requests, hasLength(1));
    expect(find.text('Club'), findsOneWidget);
    final s = f.session, generation = s.sensitive.value;
    s.didChangeAppLifecycleState(AppLifecycleState.paused);
    await t.pump();
    expect(s.foreground.value, isFalse);
    expect(s.sensitive.value, greaterThan(generation));
    expect(find.byType(Pages<Group>), findsNothing);
    expect(find.text('Club'), findsNothing);
    f.groupName = 'New club';
    s.didChangeAppLifecycleState(AppLifecycleState.resumed);
    await t.pumpAndSettle();
    expect(s.foreground.value, isTrue);
    expect(requests, hasLength(2));
    expect(find.text('New club'), findsOneWidget);
    expect(find.text(label('common.retry')), findsNothing);
  });

  testWidgets(
    'explicit feed school, zone, channel and target survive and reset together',
    (t) async {
      final f = _Community();
      await f.mount(t);
      // Only observe the route under test, after the home preview has settled.
      f.calls.clear();
      unawaited(
        f
            .router(t)
            .push<void>(
              '/community?school=west&zone=square&channel=market&linked_kind=course&linked_id=course-0',
            ),
      );
      await t.pumpAndSettle();
      final requests = f.calls.where(
        (o) => o.path.endsWith('/community/posts'),
      );
      expect(requests.single.path, endsWith('/schools/west/community/posts'));
      expect(
        requests.single.uri.queryParameters,
        containsPair('channel', 'market'),
      );
      expect(
        requests.single.uri.queryParameters,
        containsPair('zone', 'square'),
      );
      expect(
        requests.single.uri.queryParameters,
        containsPair('linked_kind', 'course'),
      );
      expect(
        requests.single.uri.queryParameters,
        containsPair('linked_id', 'course-0'),
      );
      await tapLabel(t, 'common.filters');
      await tapLabel(t, 'common.clearFilters');
      await tapLabel(t, 'common.applyFilters');
      expect(requests.last.uri.queryParameters, isNot(contains('linked_kind')));
    },
  );
  testWidgets(
    'a targeted notification opens at comments without another account or school lookup',
    (t) async {
      final f = _Community();
      await f.mount(t);
      // Only observe the route under test, after the home preview has settled.
      f.calls.clear();
      unawaited(
        f.router(t).push<void>('/post?school=west&code=$code&section=comments'),
      );
      await t.pumpAndSettle();
      expect(find.textContaining('Child reply'), findsOneWidget);
      expect(
        f.calls.where((o) => o.path.endsWith('/moderated-comments')),
        hasLength(1),
      );
      expect(
        f.calls.where((o) => o.path.endsWith('/community/meta')).single.path,
        contains('/west/'),
      );
    },
  );

  testWidgets(
    'school-visible groups expose announcements without another join or any management actions',
    (t) async {
      final f = _Community()..role = '';
      await f.open(t, 'group');
      expect(find.text('Notice'), findsOneWidget);
      expect(find.text(label('groups.requestPending')), findsOneWidget);
      expect(find.text(label('groups.applyJoin')), findsNothing);
      expect(find.text(label('groups.tabs.requests')), findsNothing);
    },
  );
  testWidgets(
    'admin cannot edit group settings or remove another administrator',
    (t) async {
      final f = _Community()..role = 'admin';
      await f.open(t, 'group');
      await tapLabel(t, 'nav.settings');
      expect(find.text(label('groups.edit')), findsNothing);
      await tapLabel(t, 'groups.tabs.members');
      expect(find.text(label('groups.memberActions.remove')), findsOneWidget);
      expect(find.text(label('groups.memberActions.setAdmin')), findsNothing);
    },
  );
  testWidgets(
    'E10-025 E13-006 group validation marks the field before any write',
    (t) async {
      final f = _Community();
      await f.open(t, 'group');
      await tapLabel(t, 'nav.settings');
      await tapLabel(t, 'groups.edit');
      await t.enterText(find.widgetWithText(TextFormField, 'Club'), 'x');
      await t.pumpAndSettle();
      await tapLabel(t, 'common.submit');
      expect(find.textContaining('2–80'), findsOneWidget);
      expect(find.text('x'), findsOneWidget);
      expect(f.writes, isEmpty);
    },
  );
  testWidgets(
    'owner archive is a revision-only patch and fields remain editable',
    (t) async {
      final f = _Community();
      await f.open(t, 'group');
      expect(find.text(label('groups.edit')), findsNothing);
      await tapLabel(t, 'nav.settings');
      await tapLabel(t, 'groups.edit');
      expect(find.widgetWithText(TextFormField, '100'), findsOneWidget);
      expect(find.widgetWithText(TextFormField, 'Math'), findsOneWidget);
      await tapLabel(t, 'groups.archiveAction');
      await tapLabel(t, 'common.confirm');
      expect(f.writes.single.data, {'archive': true, 'expected_revision': 5});
    },
  );
  testWidgets(
    'request state changes fetch another page and suppress already decided actions',
    (t) async {
      final f = _Community();
      await f.open(t, 'group');
      expect(find.text(label('groups.tabs.requests')), findsNothing);
      await tapLabel(t, 'nav.settings');
      await tapLabel(t, 'groups.tabs.requests');
      await tapLabel(t, 'groups.requestStates.approved');
      expect(f.calls.last.uri.queryParameters['state'], 'approved');
      expect(find.text(label('groups.approve')), findsNothing);
      expect(find.text(label('groups.reject')), findsNothing);
    },
  );
  testWidgets(
    'own moderated history is independent of authorship, with appeals and no nested reply action',
    (t) async {
      final f = _Community()..mine = false;
      await f.open(t, 'post');
      expect(find.textContaining('Private history'), findsOneWidget);
      expect(find.text(label('academic.review.reply')), findsOneWidget);
      await tapLabel(t, 'resources.appeal');
      await t.enterText(find.byType(TextFormField).last, 'Review please');
      await tapLabel(t, 'common.confirm');
      expect(
        f.writes.single.path,
        endsWith('/community/comments/hidden/requests'),
      );
      expect(f.writes.single.data, {
        'kind': 'appeal',
        'reason': 'Review please',
      });
      expect(
        f.calls.any((r) => r.path.endsWith('/west/community/meta')),
        isTrue,
      );
    },
  );
  testWidgets('a locked post cannot be edited, even via direct URL', (t) async {
    final f = _Community()..locked = true;
    await f.open(t, 'publish');
    expect(find.byType(TextFormField), findsNothing);
    expect(f.writes, isEmpty);
  });
  testWidgets(
    'post edits keep tags, explicitly clear links and never patch zone or channel',
    (t) async {
      final f = _Community();
      await f.open(t, 'publish');
      await tapLabel(t, 'common.submit');
      expect(f.writes.single.data, {
        'title': 'Book',
        'body': 'Contents',
        'anonymous': false,
        'tags': ['Blue'],
        'linked_kind': '',
        'expected_revision': 6,
        'media_asset_ids': <String>[],
      });
    },
  );
}
