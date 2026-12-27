import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/api_client.dart';

import 'transport.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test(
    'a protected read never reuses a validator and requires a real directive',
    () async {
      var cache = 'private';
      final sent = <String?>[];
      final s = controller(
        Transport((o) {
          sent.add(o.headers['If-None-Match'] as String?);
          return response([], cache: cache, tag: '"v1"');
        }),
      );
      await s.api.listSchools();
      expect(s.http.cacheSize, 1);
      for (final value in [
        'private',
        'public, x=",no-store,"',
        'no-store-later',
      ]) {
        cache = value;
        final receipt = NoStoreReceipt();
        await expectLater(
          s.api.listSchools(extra: receipt.extra),
          throwsA(isA<StateError>()),
        );
        expect(receipt.cacheControl, isNull);
        expect(s.http.cacheSize, 0);
      }
      cache = 'private, NO-STORE';
      final receipt = NoStoreReceipt();
      await s.api.listSchools(extra: receipt.extra);
      expect(receipt.cacheControl, cache);
      expect(sent, everyElement(isNull));
      expect(s.http.cacheSize, 0);
    },
  );
  test(
    'a stream carries the real no-store policy before the first byte',
    () async {
      var cache = 'private';
      final s = controller(
        Transport(
          (o) => ResponseBody.fromString(
            'data: 1\n\n',
            200,
            headers: {
              'content-type': ['text/event-stream'],
              'cache-control': [cache],
            },
          ),
        ),
      );
      final client = s.http.createApiClient((d) => d);
      Future<Response<ResponseBody>> stream(NoStoreReceipt receipt) =>
          client.post<ResponseBody>(
            '/api/v1/events',
            options: Options(
              responseType: ResponseType.stream,
              extra: receipt.extra,
            ),
          );
      await expectLater(stream(NoStoreReceipt()), throwsA(isA<StateError>()));
      cache = 'no-store';
      final receipt = NoStoreReceipt();
      final accepted = await stream(receipt);
      expect(receipt.cacheControl, cache);
      expect(await accepted.data!.stream.first, isNotEmpty);
    },
  );
}
