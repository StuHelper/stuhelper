import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/platform/platform_bridge.gen.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  test(
    'ArkTS vectors match StandardMessageCodec and Pigeon wire bytes',
    () async {
      final manifest = jsonDecode(
        File('ohos_template/PlatformBridge.manifest.json').readAsStringSync(),
      ) as Map<String, dynamic>;
      expect(manifest['errors'], BridgeError.values.map((e) => e.name));
      for (final vector
          in (manifest['vectors'] as List<Object?>)
              .cast<Map<String, dynamic>>()) {
        for (final codec in [
          const StandardMessageCodec(),
          PushPort.pigeonChannelCodec,
          PushEvents.pigeonChannelCodec,
          LocalAuthenticationPort.pigeonChannelCodec,
          SecureVault.pigeonChannelCodec,
        ]) {
          final data = codec.encodeMessage(vector['value'])!;
          final bytes = data.buffer.asUint8List(
            data.offsetInBytes,
            data.lengthInBytes,
          );
          expect(
            bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join(),
            vector['hex'],
          );
          expect(codec.decodeMessage(data), vector['value']);
        }
      }
    },
  );
  test(
    'Pigeon sends positional arguments and propagates hardware errors',
    () async {
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      const channel =
          'dev.flutter.pigeon.stuhelper_native.SecureVault.sealRefresh';
      const codec = StandardMessageCodec();
      messenger.setMockMessageHandler(channel, (message) async {
        expect(codec.decodeMessage(message), ['synthetic']);
        return codec.encodeMessage(['keyInvalidated', null, null]);
      });
      addTearDown(() => messenger.setMockMessageHandler(channel, null));
      await expectLater(
        SecureVault().sealRefresh('synthetic'),
        throwsA(
          isA<PlatformException>().having(
            (e) => e.code,
            'code',
            'keyInvalidated',
          ),
        ),
      );
    },
  );
}
