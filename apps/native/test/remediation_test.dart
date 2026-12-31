import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart' show RequestOptions, ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/pinned_grid.dart';
import 'package:stuhelper_native/core/router.dart' show AppRouteMeta;
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/platform/memory_preview.dart';

import 'mobile_fixture.dart';
import 'transport.dart';

String label(String key) => dictionaries[const Locale('en', 'US')]![key]!;

class _Fixture extends MobileFixture {
  _Fixture({super.gated});
  int status = 200;
  @override
  ResponseBody handle(RequestOptions o) {
    if (o.path.endsWith('/session') && status != 200) {
      calls.add(o);
      return response({'code': 'internal'}, status: status);
    }
    if (o.path.endsWith('/review-drafts') && gated) {
      calls.add(o);
      return response({'code': 'forbidden'}, status: 403);
    }
    if (o.path.endsWith('/sample-upload')) {
      calls.add(o);
      return response({'ok': true});
    }
    return super.handle(o);
  }
}

void main() {
  testWidgets('toolbar back leaves the developer pane first', (t) async {
    final f = _Fixture();
    await f.mount(t);
    f.router(t).push<void>('/developerApps').ignore();
    await t.pumpAndSettle();
    await t.tap(find.text(label('openPlatform.developers.createApp')));
    await t.pumpAndSettle();
    expect(find.byType(TextFormField), findsWidgets);
    await t.tap(find.byTooltip('Back'));
    await t.pumpAndSettle();
    expect(f.router(t).state.uri.path, '/developerApps');
    expect(find.text(label('openPlatform.developers.empty')), findsOneWidget);
    await t.tap(find.byTooltip('Back'));
    await t.pumpAndSettle();
    expect(f.router(t).state.uri.path, '/campus');
  });
  testWidgets(
    'choosing a school and updating the default are separate actions',
    (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(320, 568);
      addTearDown(t.view.resetDevicePixelRatio);
      addTearDown(t.view.resetPhysicalSize);
      final f = _Fixture();
      await f.mount(t);
      await t.tap(find.byType(ShSchoolPill));
      await t.pumpAndSettle();
      final search = find.descendant(
        of: find.byType(ShSchoolPickerSheet),
        matching: find.byType(TextField),
      );
      final icon = find.descendant(
        of: search,
        matching: shIcon(ShIconName.search),
      );
      expect(t.getSize(icon), const Size.square(18));
      await t.enterText(search, 'unknown');
      t.view.viewInsets = const FakeViewPadding(bottom: 280);
      addTearDown(t.view.resetViewInsets);
      await t.pumpAndSettle();
      expect(find.text(label('common.noOptionMatch')), findsOneWidget);
      expect(t.takeException(), isNull);
      await t.tap(find.byTooltip(label('common.clearSearch')));
      t.view.resetViewInsets();
      await t.pumpAndSettle();
      await t.tap(find.text('WEST University'));
      await t.pumpAndSettle();
      expect(f.session.http.school, 'west');
      expect(f.preferred, isEmpty);
      await t.tap(find.byType(ShSchoolPill));
      await t.pumpAndSettle();
      await t.tap(
        find.byTooltip("${label('home.makeDefault')} · EAST University"),
      );
      await t.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
      expect(f.session.http.school, 'east');
      expect(f.preferred, 'east');
    },
  );

  for (final locale in [const Locale('zh', 'CN'), const Locale('ar', 'EG')]) {
    testWidgets(
      '320dp home actions have independent touch targets $locale',
      (t) async {
        t.view.devicePixelRatio = 1;
        t.view.physicalSize = const Size(320, 800);
        addTearDown(t.view.resetDevicePixelRatio);
        addTearDown(t.view.resetPhysicalSize);
        final f = _Fixture(gated: true);
        await f.mount(t, locale: locale);
        final search = find.byTooltip(dictionaries[locale]!['common.search']!);
        final bell = find.byType(ShBell);
        final verify = find.descendant(
          of: find.byType(ShEligibilityBanner),
          matching: find.byType(FilledButton),
        );
        for (final action in [
          find.byType(ShSchoolPill),
          search,
          bell,
          verify,
        ]) {
          final size = t.getSize(action);
          expect(
            size.height,
            greaterThanOrEqualTo(44),
            reason: action.toString(),
          );
          expect(
            size.width,
            greaterThanOrEqualTo(44),
            reason: action.toString(),
          );
        }
        expect(t.getRect(search).overlaps(t.getRect(bell)), isFalse);
        expect(
          (t.getCenter(search).dx - t.getCenter(bell).dx).abs(),
          greaterThanOrEqualTo(48),
        );
        expect(t.takeException(), isNull);
      },
    );
  }

  for (final rtl in [false, true]) {
    testWidgets(
      'grid retains the leading axis and aligns cells after dragging RTL $rtl',
      (t) async {
        await t.pumpWidget(
          MaterialApp(
            home: Scaffold(
              body: Directionality(
                textDirection: rtl ? TextDirection.rtl : TextDirection.ltr,
                child: Align(
                  alignment: Alignment.topCenter,
                  child: SizedBox(
                    width: 320,
                    child: ShPinnedGrid(
                      axisWidth: 80,
                      cellWidth: 160,
                      rows: [
                        for (final index in [0, 1, 2])
                          [
                            Text('label$index'),
                            for (final value in [0, 1, 2])
                              SizedBox(
                                height: 62,
                                child: Text('cell$index-$value'),
                              ),
                          ],
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        );
        await t.pumpAndSettle();
        final axis = t.getCenter(find.text('label1')).dx;
        final initial = t.getCenter(find.text('cell0-0')).dx;
        await t.drag(find.text('cell1-0'), Offset(rtl ? 115 : -115, 0));
        await t.pumpAndSettle();
        expect(t.getCenter(find.text('label1')).dx, axis);
        final value = t.getCenter(find.text('cell0-0')).dx;
        expect((value - initial).abs(), greaterThan(50));
        expect(t.getCenter(find.text('cell1-0')).dx, value);
        expect(t.getCenter(find.text('cell2-0')).dx, value);
      },
    );
  }

  testWidgets(
    'moderation text pages preserve UTF-8 across the old 256 KiB limit',
    (t) async {
      final bytes = Uint8List.fromList(
        utf8.encode('${'x' * (256 * 1024 - 1)}😀Tail'),
      );
      await t.pumpWidget(
        MaterialApp(
          localizationsDelegates: const [StuHelperLocalizationsDelegate()],
          supportedLocales: dictionaries.keys,
          locale: const Locale('en', 'US'),
          home: Scaffold(body: MemoryPreview(bytes, 'text/plain')),
        ),
      );
      for (var i = 0; i < 16; i++) {
        await t.tap(find.text(label('common.next')));
        await t.pumpAndSettle();
      }
      expect(find.text('😀Tail'), findsOneWidget);
      expect(find.textContaining('�'), findsNothing);
    },
  );
  for (final status in [403, 503]) {
    testWidgets(
      'resume failure $status has a working recovery action',
      (t) async {
        final f = _Fixture();
        await f.mount(t);
        f.router(t).go('/profile');
        await t.pumpAndSettle();
        f.status = status;
        final s = f.session;
        s.didChangeAppLifecycleState(AppLifecycleState.paused);
        await t.pump();
        s.didChangeAppLifecycleState(AppLifecycleState.resumed);
        await t.pumpAndSettle();
        f.status = 200;
        if (status == 403) {
          expect(s.member, isFalse);
          expect(s.foreground.value, isTrue);
          f.router(t).go('/auth');
          await t.pumpAndSettle();
          final fields = find.byType(TextFormField);
          await t.enterText(fields.first, 'sample');
          await t.enterText(fields.last, 'demo');
          await t.pumpAndSettle();
          final button = find.widgetWithText(Run, label('auth.login')).last;
          await t.ensureVisible(button);
          await t.tap(button);
        } else {
          expect(s.foreground.value, isFalse);
          expect(find.byType(TextFormField), findsNothing);
          await t.tap(find.text(label('common.retry')).last);
        }
        await t.pumpAndSettle();
        expect(s.foreground.value, isTrue);
        expect(s.member, isTrue);
        expect(s.resumeError.value, isNull);
      },
    );
  }
  testWidgets(
    'restricted compose remains open without reading denied drafts',
    (t) async {
      final f = _Fixture(gated: true);
      await f.mount(t);
      await tapKey(t, 'tab-me');
      final before = f.session.denialEpoch;
      await tapKey(t, 'compose');
      expect(find.byType(BottomSheet), findsOneWidget);
      expect(find.text(label('compose.review')), findsOneWidget);
      expect(f.calls.where((o) => o.path.endsWith('/review-drafts')), isEmpty);
      expect(f.session.denialEpoch, before);
    },
  );
  testWidgets('PDF viewport paginates with buttons without hijacking drag', (
    t,
  ) async {
    int page = 1;
    await t.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: StatefulBuilder(
            builder: (context, set) => PdfViewport(
              count: 3,
              page: page,
              onPage: (n) => set(() => page = n),
              child: const ColoredBox(color: Colors.white),
            ),
          ),
        ),
      ),
    );
    await t.tap(find.byTooltip('Next page'));
    await t.pumpAndSettle();
    expect(page, 2);
    expect(find.text('2 / 3'), findsOneWidget);
    await t.tap(find.byTooltip('Previous page'));
    await t.pumpAndSettle();
    expect(page, 1);
  });
  for (final same in [true, false]) {
    testWidgets(
      'reauthentication binds the extension return route to the original owner $same',
      (t) async {
        final f = _Fixture();
        await f.mount(
          t,
          extensions: [
            StuHelperNativeExtension(
              id: 'sample',
              binaryEndpoints: const [
                NativeBinaryEndpointSpec(
                  method: 'POST',
                  template: '/api/v1/sample-upload',
                ),
              ],
              routes: {
                'sample': AppRouteMeta(
                  titleKey: 'account.title',
                  view: (_) => const Text('sample destination'),
                ),
              },
            ),
          ],
        );
        final s = f.session;
        final upload = s.http.uploadBinary(
          '/api/v1/sample-upload',
          Uint8List(1),
          'image/png',
          queryParameters: {'school': 'east', 'kind': 'a&b'},
        );
        await t.pumpAndSettle();
        await upload;
        expect(f.calls.last.uri.queryParameters, {
          'school': 'east',
          'kind': 'a&b',
        });
        final reset = s.reauthenticate('sample');
        await t.pumpAndSettle();
        await reset;
        expect(f.router(t).state.uri.path, '/auth');
        if (!same) f.account = 'other';
        final login = s.local('demo', 'demo');
        await t.pumpAndSettle();
        await login;
        expect(f.router(t).state.uri.path, same ? '/sample' : '/campus');
        expect(s.pendingIntent, isNull);
      },
    );
  }

  testWidgets('editPanel keeps draft text across background pause and resume', (
    t,
  ) async {
    final f = _Fixture();
    String? submitted;
    await f.mount(
      t,
      extensions: [
        StuHelperNativeExtension(
          id: 'edit-draft',
          routes: {
            'edit-draft': AppRouteMeta(
              titleKey: 'account.title',
              view: (c) => TextButton(
                onPressed: () {
                  var draft = '';
                  editPanel(
                    c,
                    'Draft sheet',
                    StatefulBuilder(
                      builder: (sheet, update) => Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Input('Body', (v) => update(() => draft = v)),
                          Run('Submit', () async {
                            submitted = draft;
                            if (sheet.mounted) Navigator.pop(sheet);
                          }),
                        ],
                      ),
                    ),
                  );
                },
                child: const Text('Open sheet'),
              ),
            ),
          },
        ),
      ],
    );
    f.router(t).go('/edit-draft');
    await t.pumpAndSettle();
    await t.tap(find.text('Open sheet'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextFormField), 'Unsaved reply draft');
    await t.pump();
    f.session.didChangeAppLifecycleState(AppLifecycleState.paused);
    await t.pump();
    f.session.didChangeAppLifecycleState(AppLifecycleState.resumed);
    await t.pumpAndSettle();
    expect(find.text('Unsaved reply draft'), findsOneWidget);
    await t.tap(find.text('Submit'));
    await t.pumpAndSettle();
    expect(submitted, 'Unsaved reply draft');
  });
}
