import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:dio/dio.dart' show ResponseBody;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';
import 'package:stuhelper_native/platform/file_bridge.dart';

import 'transport.dart';

const download = '/api/v1/resources/code/files/one/download';
const header = 'x-stuhelper-delivery-purpose';

void main() {
  test('E09-008 Android save consumer opens after unlink and receives all bytes once', () async {
    final data = Uint8List(140000)..last = 9;
    final action = UserExport(authorizeSave: () async => true);
    late TemporaryFiles files;
    files = TemporaryFiles(
      saveStream: (name, mime, stream) async {
        expect(action.inSystemPicker, isTrue);
        expect(files.pending, 0);
        await files.clear();
        final bytes = await stream.expand((chunk) => chunk).toList();
        expect(bytes, data);
        expect(name, 'document.pdf');
      },
    );
    await files.open(
      Stream.value(data),
      'application/pdf',
      purpose: DeliveryPurpose.explicitExport,
      userAction: action,
    );
    expect(action.available, isFalse);
    expect(files.pending, 0);
  });

  TestWidgetsFlutterBinding.ensureInitialized();
  test(
    'ambiguous and memory-only deliveries never create an export file',
    () async {
      for (final values in [
        null,
        ['unknown'],
        ['public_cacheable'],
        ['memory_only'],
        ['explicit_export', 'memory_only'],
      ]) {
        final session = controller(
          Transport(
            (_) =>
                ResponseBody.fromString('x', 200, headers: {header: ?values}),
          ),
        );
        final files = TemporaryFiles(
          launch: (_, _) async => fail('viewer opened'),
        );
        await expectLater(
          session.http.download(
            download,
            'text/plain',
            files,
            userAction: UserExport(),
          ),
          throwsFormatException,
        );
        expect(files.pending, 0);
      }
      final files = TemporaryFiles(
        launch: (_, _) async => fail('viewer opened'),
      );
      await expectLater(
        files.open(
          Stream<Uint8List>.empty(),
          'text/plain',
          purpose: DeliveryPurpose.memoryOnly,
          userAction: UserExport(),
        ),
        throwsFormatException,
      );
    },
  );
  test('no-store explicit export is single-use and the file is removed on completion', () async {
    var calls = 0;
    final session = controller(
      Transport((request) {
        expect(request.headers.containsKey('If-None-Match'), isFalse);
        calls++;
        return ResponseBody.fromString(
          'example',
          200,
          headers: {
            header: ['explicit_export'],
            'cache-control': ['private, NO-STORE'],
            'etag': ['"1"'],
          },
        );
      }),
    );
    late File exported;
    final files = TemporaryFiles(
      launch: (path, mime) async {
        exported = File(path);
        expect(await exported.readAsString(), 'example');
      },
    );
    final action = UserExport();
    await session.http.download(
      download,
      'text/plain',
      files,
      userAction: action,
    );
    expect(await exported.parent.exists(), isFalse);
    await expectLater(
      session.http.download(download, 'text/plain', files, userAction: action),
      throwsFormatException,
    );
    await session.http.download(
      download,
      'text/plain',
      files,
      userAction: UserExport(),
    );
    expect(calls, 2);
    expect(session.http.cacheSize, 0);
  });
  test('route exit and background remove in-flight plaintext', () async {
    for (final exit in [true, false]) {
      final opened = Completer<File>();
      final close = Completer<void>();
      final files = TemporaryFiles(
        launch: (path, mime) async {
          opened.complete(File(path));
          await close.future;
        },
      );
      final action = UserExport();
      final transfer = files.open(
        Stream.value(Uint8List(1)),
        'text/plain',
        purpose: DeliveryPurpose.explicitExport,
        userAction: action,
      );
      final file = await opened.future;
      if (exit) {
        await action.cancel();
      } else {
        await files.clear();
      }
      expect(await file.exists(), isFalse);
      close.complete();
      await transfer;
    }
  });
  testWidgets('no-store overrides a public image tier', (tester) async {
    final png = base64Decode(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=',
    );
    final session = controller(
      Transport(
        (_) => ResponseBody.fromBytes(
          png,
          200,
          headers: {
            header: ['public_cacheable'],
            'cache-control': ['public', 'NO-STORE'],
            'etag': ['"1"'],
          },
        ),
      ),
    );
    final bytes = await tester.runAsync(
      () => session.http.preview('/api/v1/users/example/avatar', 'image/png'),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: ShScopedImage(
          bytes: bytes!,
          purpose: DeliveryPurpose.publicCacheable,
        ),
      ),
    );
    expect(find.byType(Image), findsNothing);
    expect(PaintingBinding.instance.imageCache.currentSize, 0);
  });
}
