import 'dart:async';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_riverpod/flutter_riverpod.dart' show ProviderContainer;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/router.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/features/wiki/ast_renderer.dart';

import 'package:stuhelper_native/platform/file_bridge.dart';

import 'fixture.dart';
import 'transport.dart';
import 'wiki_test.dart' hide main;

const draftId = '00000000-1111-2222-3333-111111111111';
const proposal = '00000000-1111-2222-3333-222222222222';
const prior = '00000000-1111-2222-3333-333333333333';
const sectionId = '00000000-1111-2222-3333-666666666666';
const pageId = '00000000-1111-2222-3333-777777777777';
const workspace = '$base/me/workspace';
const myDraft = '$base/me/drafts/$draftId';
const submission = '$base/me/submissions/$proposal';
const editor = '/wikiEditor?school=east&code=$code';
const editPath = '$path/edit-context';
const historyPath = '$path/history';
const previewPath = '$base/preview';
const published = {...version, 'author': null, 'checked': true};
final original = {
  ...published,
  'id': prior,
  'version_no': 1,
  'title': 'Before',
};
const draft = {
  'id': draftId,
  'short_code': code,
  'page_id': pageId,
  'base_revision_id': rev,
  'page_revision': 2,
  'revision': 1,
  'expires_at': now,
  'updated_at': now,
  'title': 'New article',
  'markdown': 'My text',
  'summary': 'My summary',
};
const pending = {
  'id': proposal,
  'short_code': code,
  'page_id': pageId,
  'base_revision_id': rev,
  'page_revision': 2,
  'task_id': 't',
  'ticket_no': 'WK-1',
  'submitted_at': now,
  'state': 'waiting',
  'decision_action': '',
  'title': 'Submitted',
  'markdown': 'Private body',
  'summary': 'Changes',
};
const edit = {
  'page_id': pageId,
  'page_revision': 2,
  'protection': 'open',
  'edit_mode': 'review_required',
  'can_edit': true,
  'can_direct_publish': false,
  'can_submit_review': true,
  'revision': published,
  'markdown': 'Online',
};
const work = {'edit_mode': 'review_required', 'items': <Object>[]};
final tree = {
  'sections': [
    {
      'id': sectionId,
      'slug': 'guide',
      'nav_group': 'Info',
      'sort_order': 1,
      'page_count': 1,
      'names': {'en-US': 'Guide'},
    },
  ],
  'pages': [
    {...entry, 'id': pageId, 'section_id': sectionId},
  ],
};
Map<String, Object?> preview(String text) => {
  'images': <Object>[],
  'resolved_links': <Object>[],
  'toc': <Object>[],
  'nodes': [
    {'type': 'document', 'index': 0, 'parent_index': -1},
    {'type': 'paragraph', 'index': 1, 'parent_index': 0},
    {'type': 'text', 'index': 2, 'parent_index': 1, 'text': text},
  ],
};

ResponseBody privateReply(Object? data, {int status = 200}) =>
    response(data, status: status, cache: 'no-store');

class CollaborationApi extends ReaderApi {
  CollaborationApi() {
    overrides.addAll({
      workspace: () => privateReply(work),
      '$base/tree': () => privateReply(tree),
      '$base/sections': () => privateReply({'items': tree['sections']}),
      editPath: () => privateReply(edit),
      previewPath: () => privateReply(preview('Rendered')),
      historyPath: () => privateReply({
        'items': [published, original],
      }),
    });
  }
  List<RequestOptions> at(String endpoint) =>
      requests.where((r) => r.uri.path == endpoint).toList();
}

Finder field(String name) => find.byKey(ValueKey(name));
Future<void> type(WidgetTester tester, String key, String value) async {
  await tester.enterText(field(key), value);
  await tester.pump();
}

Future<void> large(WidgetTester tester) async {
  await tester.binding.setSurfaceSize(const Size(460, 1800));
  addTearDown(() => tester.binding.setSurfaceSize(null));
}

Future<void> waitPreview(WidgetTester tester) async {
  await tester.pump(const Duration(milliseconds: 500));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
    'E10-001 E10-021 Wiki retains local edits during picker pause and confirms toolbar leave',
    (t) async {
      await large(t);
      final picker = _Picker()..waiting = Completer<PickedFile?>();
      final api = CollaborationApi();
      await _mountWithPicker(t, api, picker);
      final c = t.element(field('wiki.markdown'));
      final s = c.session;
      await t.enterText(field('wiki.markdown'), 'Draft in progress');
      await t.pump();
      await t.tap(find.byTooltip(tr('wiki.image')));
      await t.pump();
      s.didChangeAppLifecycleState(AppLifecycleState.paused);
      await t.pump();
      picker.waiting!.complete(null);
      s.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await t.pumpAndSettle();
      expect(find.text('Draft in progress'), findsOneWidget);
      await t.tap(find.byTooltip(tr('common.goHome')));
      await t.pumpAndSettle();
      expect(find.text(tr('common.leaveUnsaved')), findsOneWidget);
    },
  );

  test('wiki collaboration routes preserve the owning school and require membership and capability', () {
    final s = controller(Transport((_) => privateReply(null)));
    for (final name in ['wikiEditor', 'wikiHistory', 'wikiWorkspace']) {
      final route = routes[name]!;
      expect(route.schoolSource, RouteSchoolSource.resource);
      expect(route.currentWhenUntargeted && route.school && route.sliver, true);
      expect(route.member && route.protectedContent && route.sensitive, true);
      expect(route.enabled(s), false);
      s.capabilities = ['wiki'];
      expect(route.enabled(s), true);
      expect(route.allows(s), false);
      expect(
        route.queryFor(s, {'school': 'east', 'code': code})['school'],
        'east',
      );
      s.capabilities = [];
    }
  });

  testWidgets(
    'a cacheable response cannot populate the private edit form or reappear from an ETag',
    (tester) async {
      final api = CollaborationApi();
      api.overrides[editPath] = () => response(edit, tag: '"wrong"');
      await api.mount(tester, editor);
      expect(find.text('Online', skipOffstage: false), findsNothing);
      expect(find.byType(TextField), findsNothing);
      api.overrides[editPath] = () => privateReply(edit);
      await tap(tester, find.text(tr('common.retry')));
      expect(api.at(editPath).last.headers['If-None-Match'], isNull);
      expect(find.text('Online'), findsOneWidget);
    },
  );

  testWidgets(
    'new page saves a scoped draft, submits exactly once, shows and withdraws its proposal',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      final saved = {...draft, 'base_revision_id': null};
      var sent = false, withdrawn = false;
      final gate = Completer<ResponseBody>();
      api.overrides['$base/pages'] = () => privateReply({
        'page': {'id': pageId, 'revision': 2, 'short_code': code},
        'draft': saved,
      });
      api.overrides[workspace] = () => privateReply({
        ...work,
        'items': [
          if (sent)
            {
              'short_code': code,
              'submission_id': proposal,
              'title': 'Proposal',
              'updated_at': now,
              'decision_action': withdrawn ? 'withdrawn' : '',
            },
        ],
      });
      api.overrides[editPath] = () => privateReply(
        {
          ...edit,
          'markdown': '',
          'can_submit_review': !sent || withdrawn,
          if (!sent) 'draft': saved,
          if (sent && !withdrawn) 'pending': pending,
        }..remove('revision'),
      );
      api.overrides['$path/submissions'] = () => gate.future;
      api.overrides[submission] = () => privateReply({
        ...pending,
        if (withdrawn) ...{'state': 'failed', 'decision_action': 'withdrawn'},
      });
      api.overrides['$submission/withdraw'] = () {
        withdrawn = true;
        return privateReply({'id': proposal});
      };
      await api.mount(tester, '/wikiWorkspace?school=east');
      await tap(tester, find.text(tr('wiki.new')));
      await tap(tester, find.text(tr('wiki.parent')));
      await tap(tester, find.text('Tree page'));
      await type(tester, 'wiki.article', 'New article');
      await type(tester, 'wiki.markdown', 'My text');
      await type(tester, 'wiki.summary', 'My summary');
      await waitPreview(tester);
      expect(find.text('Rendered'), findsOneWidget);
      expect(api.at(previewPath).last.data, {'markdown': 'My text'});
      await tap(tester, find.text(tr('academic.editor.saveDraft')));
      expect(api.at('$base/pages').single.data, {
        'title': 'New article',
        'summary': 'My summary',
        'slug': '',
        'markdown': 'My text',
        'section_id': sectionId,
        'parent_id': pageId,
      });
      await tester.tap(find.text(tr('wiki.review')));
      await tester.tap(find.text(tr('wiki.review')));
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump(const Duration(milliseconds: 50));
      expect(api.at('$path/submissions').single.data, {
        'base_revision_id': null,
        'expected_page_revision': 2,
        'request_review': true,
        'draft_id': draftId,
        'expected_draft_revision': 1,
      });
      sent = true;
      gate.complete(
        privateReply({
          'state': 'waiting',
          'page_revision': 2,
          'submission_id': proposal,
        }),
      );
      await tester.pumpAndSettle();
      expect(find.textContaining('WK-1'), findsOneWidget);
      await tap(tester, find.text(tr('resources.withdraw')));
      expect(find.textContaining(tr('wiki.withdrawn')), findsOneWidget);
      expect(
        api.at('$submission/withdraw').single.headers['Idempotency-Key'],
        isNotEmpty,
      );
      expect(
        api.at('$path/submissions').single.headers['Idempotency-Key'],
        isNotEmpty,
      );
      expect(api.at('$base/pages'), hasLength(1));
    },
  );

  for (final problem in ['wiki_base_changed', 'wiki_page_changed']) {
    testWidgets('preserves edits and rebases a draft on $problem', (
      tester,
    ) async {
      await large(tester);
      final api = CollaborationApi();
      var refreshed = false;
      api.overrides[editPath] = () => privateReply({
        ...edit,
        'draft': {...draft, 'revision': refreshed ? 2 : 1},
        if (refreshed) ...{
          'page_revision': 3,
          'revision': original,
          'markdown': 'Latest copy',
        },
      });
      api.overrides[myDraft] = () => privateReply({
        ...draft,
        'revision': refreshed ? 3 : 2,
        'base_revision_id': refreshed ? prior : rev,
        'markdown': 'Local edit',
      });
      api.overrides['$path/submissions'] = () {
        if (refreshed) {
          return privateReply({
            'state': 'published',
            'page_revision': 4,
            'revision_id': rev,
          });
        }
        refreshed = true;
        return privateReply({'code': problem}, status: 409);
      };
      await api.mount(tester, editor);
      await type(tester, 'wiki.markdown', 'Local edit');
      await tap(tester, find.text(tr('wiki.review')));
      expect(find.text(tr('wiki.merge')), findsOneWidget);
      expect(find.textContaining('Latest copy'), findsOneWidget);
      expect(
        tester.widget<TextField>(field('wiki.markdown')).controller!.text,
        'Local edit',
      );
      await tap(tester, find.text(tr('common.retryOriginal')));
      expect(
        api.at(myDraft).last.data,
        containsPair('rebase_revision_id', prior),
      );
      expect(
        api.at(myDraft).last.data,
        containsPair('expected_draft_revision', 2),
      );
      expect(
        api.at('$path/submissions').last.data,
        containsPair('expected_page_revision', 3),
      );
      expect(
        api.at('$path/submissions').last.data,
        containsPair('base_revision_id', prior),
      );
      expect(find.text('Article'), findsOneWidget);
    });
  }

  testWidgets(
    'concurrent draft changes lock writes and preserve local work until an explicit reload',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      api.overrides['$path/drafts'] = () =>
          privateReply({...draft, 'revision': 4});
      await api.mount(tester, editor);
      await type(tester, 'wiki.markdown', 'Keep local');
      await tap(tester, find.text(tr('academic.editor.saveDraft')));
      expect(find.text(tr('error.wiki_draft_changed')), findsOneWidget);
      expect(find.text('Keep local'), findsOneWidget);
      expect(api.at(myDraft), isEmpty);
      api.overrides[editPath] = () => privateReply({
        ...edit,
        'draft': {...draft, 'revision': 4},
      });
      await tap(tester, find.text(tr('wiki.reload')));
      expect(find.text('My text'), findsOneWidget);
    },
  );

  testWidgets(
    'bad identifiers, unsafe slugs and denied previews cannot write or redisplay content',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      final router = await api.mount(
        tester,
        '/wikiEditor?school=east&code=bad',
      );
      expect(find.text(tr('wiki.unavailable')), findsOneWidget);
      expect(api.at(workspace), isEmpty);
      router.go(editor);
      await tester.pumpAndSettle();
      await type(tester, 'wiki.slug', '../bad');
      await type(tester, 'wiki.summary', 'Update');
      expect(
        tester
            .widget<FilledButton>(
              find.widgetWithText(FilledButton, tr('wiki.review')),
            )
            .onPressed,
        isNull,
      );
      api.overrides[previewPath] = () =>
          privateReply({'code': 'forbidden'}, status: 403);
      await type(tester, 'wiki.markdown', 'Sensitive text');
      await waitPreview(tester);
      expect(find.text('Sensitive text', skipOffstage: false), findsNothing);
      expect(find.text(tr('error.forbidden')), findsOneWidget);
      expect(api.at('$path/submissions'), isEmpty);
    },
  );

  testWidgets(
    'a late preview is cancelled on a new edit and on backgrounding',
    (tester) async {
      final api = CollaborationApi();
      final gate = Completer<ResponseBody>();
      api.overrides[previewPath] = () => gate.future;
      await api.mount(tester, editor);
      await type(tester, 'wiki.markdown', 'Sensitive text');
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pump(const Duration(milliseconds: 50));
      final first = api.at(previewPath).last;
      await type(tester, 'wiki.markdown', 'Replacement');
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pump(const Duration(milliseconds: 50));
      expect(first.cancelToken!.isCancelled, true);
      final last = api.at(previewPath).last;
      tester
          .element(field('wiki.markdown'))
          .session
          .didChangeAppLifecycleState(AppLifecycleState.paused);
      await tester.pump();
      expect(last.cancelToken!.isCancelled, true);
      gate.complete(privateReply(preview('Should never display')));
      await tester.pumpAndSettle();
      expect(find.text('Replacement', skipOffstage: false), findsNothing);
      expect(
        find.text('Should never display', skipOffstage: false),
        findsNothing,
      );
    },
  );

  testWidgets(
    'private workspace retries and paginates reports without exposing removed pages',
    (tester) async {
      final api = CollaborationApi();
      var count = 0;
      const endpoint = '$base/me/reports';
      api.overrides[endpoint] = () {
        if (count++ == 0) return privateReply({}, status: 503);
        return privateReply({
          'items': [
            {
              'category': 'other',
              'created_at': now,
              'decision_action': count == 2 ? 'hide' : '',
              'id': 'r$count',
              'ticket_no': 'R-$count',
              'state': 'waiting',
              if (count == 2) 'title': 'Visible report',
            },
          ],
          if (count == 2) 'next_cursor': 'cursor+signed',
        });
      };
      await api.mount(tester, '/wikiWorkspace?school=east&tab=reports');
      await tap(tester, find.text(tr('common.retry')));
      expect(find.textContaining('Visible report'), findsOneWidget);
      expect(find.text(tr('common.loadMore')), findsNothing);
      expect(api.at(endpoint).last.queryParameters['cursor'], 'cursor+signed');
      expect(find.textContaining(tr('wiki.unavailable')), findsOneWidget);
      expect(find.textContaining(tr('wiki.hidden')), findsOneWidget);
    },
  );

  testWidgets(
    'a selected revision uses the scoped AST, a comparison uses the exact requested pair',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      api.overrides['$path/revisions/$prior'] = () => privateReply({
        ...original,
        'markdown': 'Private source',
        ...preview('Historical article'),
      });
      api.overrides['$path/diff'] = () => privateReply({
        'from': {...original, 'markdown': 'Same\nOld line'},
        'to': {...published, 'markdown': 'Same\nNew line'},
        'added_lines': 1,
        'removed_lines': 1,
      });
      await api.mount(tester, '/wikiHistory?school=east&code=$code');
      await tap(tester, find.textContaining('Before'));
      expect(find.byType(WikiAstRenderer), findsOneWidget);
      expect(find.text('Historical article'), findsOneWidget);
      for (final (key, value) in [('wiki.from', 1), ('wiki.to', 2)]) {
        await tap(tester, field(key));
        await tap(tester, find.text('Version $value').last);
      }
      expect(api.at('$path/diff').single.queryParameters, {
        'from': prior,
        'to': rev,
      });
      expect(find.text('Historical article'), findsNothing);
      expect(find.textContaining('Old line'), findsOneWidget);
      expect(find.textContaining('New line'), findsOneWidget);
    },
  );

  testWidgets(
    'during closure a proposal remains readable and withdrawable, and the private draft can be deleted',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      var withdrawn = false;
      api.overrides['/api/v1/auth/session'] = () => privateReply({
        ...principal().toJson(),
        'closure_effective_at': '2099-02-03T00:00:00Z',
      });
      api.overrides[workspace] = () => privateReply({
        ...work,
        'items': [
          {
            'short_code': code,
            'draft_id': draftId,
            'draft_revision': 4,
            'decision_action': '',
            'title': 'Draft',
            'updated_at': now,
          },
          {
            'short_code': code,
            'submission_id': proposal,
            'title': 'Proposal',
            'updated_at': now,
            'decision_action': '',
          },
        ],
      });
      api.overrides[submission] = () => privateReply({
        ...pending,
        if (withdrawn) ...{'state': 'failed', 'decision_action': 'withdrawn'},
      });
      api.overrides['$submission/withdraw'] = () {
        withdrawn = true;
        return privateReply({'id': proposal});
      };
      api.overrides[myDraft] = () => privateReply(null, status: 204);
      await api.mount(tester, '$editor&id=$proposal');
      expect(find.byType(TextField), findsNothing);
      await tap(tester, find.textContaining('WK-1'));
      expect(find.text('Private body'), findsOneWidget);
      await tap(tester, find.text(tr('resources.withdraw')));
      expect(find.textContaining(tr('wiki.withdrawn')), findsOneWidget);
      expect(api.at(editPath), isEmpty);
      await tap(tester, find.text(tr('me.deleteDraft')));
      await tap(tester, find.text(tr('common.cancel')));
      expect(api.at(myDraft), isEmpty);
      await tap(tester, find.text(tr('me.deleteDraft')));
      await tap(tester, find.text(tr('common.confirm')));
      expect(api.at(myDraft).single.method, 'DELETE');
      expect(api.at(myDraft).single.data, {'expected_draft_revision': 4});
      expect(api.at(editPath), isEmpty);
      expect(find.text(tr('wiki.new')), findsNothing);
    },
  );

  testWidgets(
    'direct publication retries a lost response with the identical key and body',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      api.overrides[editPath] = () => privateReply({
        ...edit,
        'can_direct_publish': true,
        'edit_mode': 'trusted_publish',
      });
      var attempts = 0;
      api.overrides['$path/submissions'] = () => ++attempts == 1
          ? privateReply({}, status: 503)
          : privateReply({
              'state': 'published',
              'page_revision': 3,
              'revision_id': rev,
            });
      await api.mount(tester, editor);
      await type(tester, 'wiki.summary', 'Explain this revision');
      await tap(tester, find.text(tr('wiki.requestReview')));
      expect(find.text(tr('wiki.review')), findsOneWidget);
      await tap(tester, find.text(tr('wiki.requestReview')));
      await tap(tester, find.text(tr('wiki.publish')));
      expect(find.text(tr('common.uncertain')), findsOneWidget);
      expect(tester.widget<TextField>(field('wiki.markdown')).readOnly, true);
      await tap(tester, find.text(tr('common.retryOriginal')));
      final sent = api.at('$path/submissions');
      expect(sent, hasLength(2));
      expect(sent.first.data, sent.last.data);
      expect(sent.first.data, containsPair('request_review', false));
      expect(sent.first.headers['Idempotency-Key'], isNotEmpty);
      expect(
        sent.first.headers['Idempotency-Key'],
        sent.last.headers['Idempotency-Key'],
      );
      expect(find.text('Article'), findsOneWidget);
    },
  );

  testWidgets(
    'selection tools and scoped page completion keep Markdown editable',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      await api.mount(tester, editor);
      final body = tester.widget<TextField>(field('wiki.markdown')).controller!;
      body.selection = const TextSelection(baseOffset: 0, extentOffset: 6);
      await tap(tester, find.byTooltip(tr('wiki.bold')));
      expect(body.text, '**Online**');
      await type(tester, 'wiki.markdown', 'Intro [[guide');
      await waitPreview(tester);
      expect(api.at('$base/search').last.queryParameters['q'], 'guide');
      await tap(tester, find.text('First result'));
      expect(body.text, 'Intro [First result](wiki://$code)');
      await waitPreview(tester);
      expect(api.at(previewPath).last.data, {
        'markdown': body.text,
        'short_code': code,
      });
    },
  );

  testWidgets(
    'Wiki image upload is school scoped, previews initially in memory and then only via the saved draft',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      final picker = _Picker();
      const uploads = '/api/v1/media/uploads';
      final receipt = {
        'id': 'upload',
        'filename': 'a[1].png',
        'declared_size': bytes.length,
        'uploaded_bytes': 0,
        'state': 'uploading',
      };
      api.overrides[uploads] = () => privateReply(receipt);
      api.overrides['$uploads/upload/content'] = () => privateReply({
        ...receipt,
        'uploaded_bytes': bytes.length,
        'state': 'ready',
        'asset_id': asset,
        'detected_mime': 'image/png',
      });
      api.overrides[previewPath] = () => privateReply({
        ...preview('unused'),
        'images': [image.toJson()..remove('url')],
        'nodes': [
          {'type': 'document', 'index': 0, 'parent_index': -1},
          {
            'type': 'image',
            'index': 1,
            'parent_index': 0,
            'asset_id': asset,
            'alt': 'Figure',
          },
        ],
      });
      api.overrides[editPath] = () => privateReply({
        ...edit,
        'draft': {...draft, 'markdown': ''},
      });
      api.overrides[myDraft] = () => privateReply({
        ...draft,
        'revision': 2,
        'markdown': '![a1.png](wiki-asset://$asset)',
      });
      api.overrides['$myDraft/images/$asset'] = () => binary();
      await _mountWithPicker(tester, api, picker);
      picker.name = 'wrong.gif';
      await tap(tester, find.byTooltip(tr('wiki.image')));
      expect(api.at(uploads), isEmpty);
      expect(find.text(tr('wiki.imageLimit')), findsWidgets);
      picker.name = 'a[1].png';
      await tap(tester, find.byTooltip(tr('wiki.image')));
      await waitPreview(tester);
      // Let the real byte-stream completion run outside the fake clock.
      final body = tester.widget<TextField>(field('wiki.markdown')).controller!;
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 60)),
      );
      await tester.pumpAndSettle();
      expect(api.at(uploads).single.queryParameters['school'], 'east');
      expect(
        api.at(uploads).single.data,
        containsPair('purpose', 'wiki_image'),
      );
      expect(api.at('$uploads/upload/content').single.method, 'PUT');
      expect(body.text, '![a1.png](wiki-asset://$asset)');
      await waitPreview(tester);
      expect(
        api.at(previewPath).last.data,
        containsPair('markdown', '![a1.png](wiki-asset://$asset)'),
      );
      expect(find.byType(ShScopedImage), findsOneWidget);
      expect(api.at('$myDraft/images/$asset'), isEmpty);
      expect(api.at(imagePath), isEmpty);
      await tap(tester, find.text(tr('academic.editor.saveDraft')));
      await waitPreview(tester);
      expect(
        api.at(myDraft).single.data,
        containsPair('expected_draft_revision', 1),
      );
      expect(
        api.at('$myDraft/images/$asset').last.headers['Cache-Control'],
        'no-store',
      );
      expect(api.at(imagePath), isEmpty);
      final session = tester.element(field('wiki.markdown')).session;
      session.http.clear();
      await tester.pumpAndSettle();
      expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
      expect(find.byType(WikiAstRenderer, skipOffstage: false), findsNothing);
    },
  );

  testWidgets(
    'a private submission image is bound to the selected proposal and cleared on denial',
    (tester) async {
      await large(tester);
      final api = CollaborationApi();
      const photo = '$submission/images/$asset';
      api.overrides[workspace] = () => privateReply({
        ...work,
        'items': [
          {
            'short_code': code,
            'submission_id': proposal,
            'title': 'Proposal',
            'updated_at': now,
            'decision_action': 'reject',
          },
        ],
      });
      api.overrides[submission] = () => privateReply({
        ...pending,
        'state': 'failed',
        'decision_action': 'reject',
        'image_ids': [asset],
      });
      api.overrides[photo] = () => binary();
      await api.mount(tester, '/wikiWorkspace?school=east');
      expect(find.textContaining(code), findsOneWidget);
      await tap(tester, find.text('Proposal'));
      expect(api.at(submission), hasLength(1));
      expect(find.text(tr('resources.withdraw')), findsNothing);
      await tap(tester, find.textContaining('WK-1'));
      expect(api.at(photo).single.headers['Cache-Control'], 'no-store');
      expect(api.at(imagePath), isEmpty);
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 60)),
      );
      await tester.pumpAndSettle();
      expect(find.byType(ShScopedImage), findsOneWidget);
      expect(find.byType(RawImage), findsOneWidget);
      tester
          .element(field('wiki.markdown'))
          .session
          .http
          .invalidateAuthorization();
      await tester.pumpAndSettle();
      expect(find.byType(ShScopedImage, skipOffstage: false), findsNothing);
      expect(find.text('Private body', skipOffstage: false), findsNothing);
    },
  );

  testWidgets(
    'revision mismatch is hidden and a late history response cannot replace a fresh selection',
    (tester) async {
      final api = CollaborationApi();
      const first = '$path/revisions/$prior', second = '$path/revisions/$rev';
      final gate = Completer<ResponseBody>();
      api.overrides[first] = () => gate.future;
      api.overrides[second] = () => privateReply({
        ...original,
        'markdown': 'Old',
        ...preview('Wrong version'),
      });
      await api.mount(tester, '/wikiHistory?school=east&code=$code');
      await tester.tap(find.textContaining('Before'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));
      await tester.tap(find.textContaining('Article'));
      await tester.pumpAndSettle();
      expect(api.at(first).single.cancelToken!.isCancelled, true);
      gate.complete(
        privateReply({...original, 'markdown': 'Old', ...preview('Too late')}),
      );
      await tester.pumpAndSettle();
      expect(find.text('Wrong version'), findsNothing);
      expect(find.text('Too late'), findsNothing);
      expect(find.text(tr('common.retry')), findsOneWidget);
      api.overrides[second] = () => privateReply({
        ...published,
        'markdown': 'New',
        ...preview('Selected revision'),
      });
      await tap(tester, find.text(tr('common.retry')));
      expect(find.text('Selected revision'), findsOneWidget);
    },
  );

  testWidgets(
    'reader exposes a copyable exact wiki anchor and clears its dialog on revocation',
    (tester) async {
      final api = CollaborationApi();
      await api.mount(tester, '/wikiPage?school=east&code=$code');
      await tap(tester, find.byTooltip(tr('wiki.anchor')).first);
      expect(find.text('wiki://$code#section1'), findsOneWidget);
      tester
          .element(find.byType(AlertDialog))
          .session
          .http
          .invalidateAuthorization();
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog, skipOffstage: false), findsNothing);
      expect(find.byType(WikiAstRenderer, skipOffstage: false), findsNothing);
    },
  );

  testWidgets('a saved wiki page can move to another folder from the reader', (
    tester,
  ) async {
    final api = CollaborationApi()..saved = true;
    api.overrides['/api/v1/favorites/folders'] = () => privateReply({
      'items': [
        {
          'id': 'folder',
          'name': 'Default',
          'is_default': true,
          'revision': 1,
          'sort_order': 1,
        },
        {
          'id': 'another',
          'name': 'Reading list',
          'is_default': false,
          'revision': 1,
          'sort_order': 2,
        },
      ],
    });
    await api.mount(tester, '/wikiPage?school=east&code=$code');
    await tap(tester, find.text(tr('favorites.move')));
    await tap(tester, find.text('Reading list'));
    expect(api.at('/api/v1/favorites/targets/set').single.data, {
      'folder_id': 'another',
      'target_id': 'p',
      'target_kind': 'wiki',
    });
  });

  testWidgets(
    'read only permissions prevent creation and editing even on direct routes',
    (tester) async {
      final api = CollaborationApi();
      api.overrides[workspace] = () =>
          privateReply({...work, 'edit_mode': 'read_only'});
      api.overrides[editPath] = () => privateReply({
        ...edit,
        'can_edit': false,
        'can_submit_review': false,
      });
      final router = await api.mount(tester, '/wikiEditor?school=east');
      expect(find.byType(TextField), findsNothing);
      expect(api.at('$base/tree'), isEmpty);
      router.go(editor);
      await tester.pumpAndSettle();
      expect(find.byType(TextField), findsNothing);
      expect(find.text(tr('academic.editor.saveDraft')), findsNothing);
      expect(api.at(previewPath), isEmpty);
    },
  );
}

class _Picker implements FilePickerPort {
  Completer<PickedFile?>? waiting;
  String name = 'a[1].png';
  @override
  Future<PickedFile?> pick({bool image = false}) async {
    expect(image, true);
    if (waiting != null) return waiting!.future;
    return (name: name, size: bytes.length, bytes: Stream.value(bytes));
  }
}

Future<void> _mountWithPicker(
  WidgetTester tester,
  CollaborationApi api,
  FilePickerPort picker,
) async {
  final browser = TestBrowser();
  final container = ProviderContainer(
    overrides: [
      sessionProvider.overrideWith(
        () => SessionController(
          picker: picker,
          adapter: Transport(api.handle),
          schoolStore: MemorySchools(),
          vault: MemoryVault(),
          browser: browser,
          receiver: browser,
        ),
      ),
    ],
  );
  addTearDown(container.dispose);
  final session = container.read(sessionProvider.notifier)..language(en);
  session.http.access = 'access';
  await tester.runAsync(session.recheck);
  session.capabilities = ['wiki', 'media'];
  final navigation = NativeRouter(session, []);
  addTearDown(navigation.dispose);
  await tester.pumpWidget(
    AppScope(
      session: session,
      child: MaterialApp.router(
        routerConfig: navigation.router,
        locale: en,
        supportedLocales: dictionaries.keys,
        localizationsDelegates: delegates,
      ),
    ),
  );
  await tester.pumpAndSettle();
  navigation.router.go(editor);
  await tester.pumpAndSettle();
}
