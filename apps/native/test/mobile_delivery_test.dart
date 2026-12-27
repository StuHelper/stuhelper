import 'dart:async';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';
import 'package:stuhelper_native/core/api_client.dart';

import 'transport.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test(
    'external avatar omits credentials and refuses redirects and non-images',
    () async {
      var status = 200;
      var mime = 'image/png';
      final s = controller(
        Transport((o) {
          expect(o.uri.host, 'images.example.org');
          expect(o.followRedirects, isFalse);
          expect(
            o.headers.keys.map((s) => s.toLowerCase()),
            isNot(contains('authorization')),
          );
          expect(
            o.headers.keys.map((s) => s.toLowerCase()),
            isNot(contains('cookie')),
          );
          return ResponseBody.fromBytes(
            [1, 2, 3],
            status,
            headers: {
              'content-type': [mime],
            },
          );
        }),
      );
      s.http.access = 'synthetic';
      const url = 'https://images.example.org/file';
      final bytes = await s.http.externalAvatar(url);
      expect(bytes, [1, 2, 3]);
      expect(requiresDirectDecode(bytes), isTrue);
      mime = 'text/html';
      await expectLater(s.http.externalAvatar(url), throwsFormatException);
      status = 307;
      await expectLater(
        s.http.externalAvatar(url),
        throwsA(isA<DioException>()),
      );
      for (final value in [
        'http://a.example.org',
        'https://u@a.example.org',
        'https://a.example.org/#a',
      ]) {
        await expectLater(s.http.externalAvatar(value), throwsFormatException);
      }
    },
  );

  test(
    'cancelling a pending local read aborts the open upload for this owner',
    () async {
      final started = Completer<void>();
      final aborted = Completer<void>();
      final source = StreamController<Uint8List>(onListen: started.complete);
      final cancel = PreviewCancellation();
      final s = controller(
        Transport((o) {
          if (o.method == 'DELETE') {
            expect(o.path, '/api/v1/media/uploads/first');
            aborted.complete();
          }
          return response(
            const Upload(
              id: 'first',
              declaredSize: 1,
              filename: 'a.txt',
              state: 'open',
              uploadedBytes: 0,
            ),
          );
        }),
      );
      final uploading = s.http.upload(
        (size: 1, name: 'a.txt', bytes: source.stream),
        CreateUploadBodyPurpose.resourceFile,
        cancellation: cancel,
        onComplete: (_) => fail('cancelled transfer returned a receipt'),
      );
      await started.future;
      cancel.cancel();
      await expectLater(uploading, throwsA(anything));
      await aborted.future.timeout(const Duration(seconds: 3));
      await source.close();
    },
  );

  test('account feedback attachments omit the active school', () async {
    final s = controller(
      Transport((o) {
        expect(o.uri.queryParameters.containsKey('school'), isFalse);
        return response(
          const Upload(
            id: 'f',
            declaredSize: 1,
            filename: 'proof.txt',
            uploadedBytes: 1,
            state: 'complete',
            assetId: 'proof',
          ),
        );
      }),
    );
    s.http.changeSchool('east');
    final result = await s.http.upload((
      size: 1,
      name: 'proof.txt',
      bytes: Stream.value(Uint8List(1)),
    ), CreateUploadBodyPurpose.feedbackAttachment);
    expect(result, 'proof');
  });

  test(
    'both immediate and chunked uploads return their actual receipt once',
    () async {
      for (final existing in [true, false]) {
        const ready = Upload(
          id: 'u',
          declaredSize: 1,
          filename: 'a.txt',
          state: 'complete',
          uploadedBytes: 1,
          sha256: 'digest',
          assetId: 'a',
        );
        final s = controller(
          Transport(
            (o) => response(
              existing || o.method == 'PUT'
                  ? ready
                  : const Upload(
                      id: 'u',
                      declaredSize: 1,
                      filename: 'a.txt',
                      state: 'open',
                      uploadedBytes: 0,
                    ),
            ),
          ),
        );
        final receipts = <Upload>[];
        expect(
          await s.http.upload(
            (size: 1, name: 'a.txt', bytes: Stream.value(Uint8List(1))),
            CreateUploadBodyPurpose.resourceFile,
            onComplete: receipts.add,
          ),
          'a',
        );
        expect(receipts.single.sha256, 'digest');
      }
    },
  );
}
