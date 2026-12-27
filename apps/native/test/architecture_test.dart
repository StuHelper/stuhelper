import 'dart:io';

import 'package:flutter/widgets.dart' show Locale;
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';
import 'package:stuhelper_native/l10n/localizations.dart';

void main() {
  test('FFI compute bindings retain Dart safepoints', () {
    final source = File('lib/core/rust_core_ffi.dart').readAsStringSync();
    expect(source, isNot(matches(RegExp(r'isLeaf\s*:\s*true'))));
  });

  test(
    'merged locale maps are immutable and scoped to the extension set',
    () async {
      const en = Locale('en', 'US');
      const bundle = {
        'zh-CN': {'example': 'fallback'},
        'en-US': {'example': 'localized'},
      };
      final first = await const StuHelperLocalizationsDelegate(
        extraBundles: [bundle],
      ).load(en);
      final next = await StuHelperLocalizationsDelegate(extraBundles: [bundle])
          .load(en);
      expect(identical(first, next), isTrue);
      expect(first['example'], 'localized');
      expect(() => first['example'] = 'changed', throwsUnsupportedError);
      final other = await const StuHelperLocalizationsDelegate(
        extraBundles: [
          {
            'zh-CN': {'example': 'other'},
          },
        ],
      ).load(en);
      expect(other['example'], 'other');
    },
  );

  test(
    'cold start keeps the kernel lazy and uses one small timezone database',
    () {
      final dart = Directory('lib')
          .listSync(recursive: true)
          .whereType<File>()
          .where((f) => f.path.endsWith('.dart'));
      final initializers = <String>[];
      for (final file in dart) {
        final source = file.readAsStringSync();
        expect(
          source,
          isNot(contains('package:timezone/data/latest.dart')),
          reason: file.path,
        );
        if (source.contains('package:timezone/data/latest_10y.dart')) {
          initializers.add(file.path);
        }
      }
      expect(initializers, ['lib/core/class_day.dart']);
      for (final path in [
        'lib/main.dart',
        'lib/core/session_controller.dart',
      ]) {
        expect(
          File(path).readAsStringSync(),
          isNot(
            matches(RegExp(r'rust_core_ffi|RustCoreFfi|initializeTimeZones')),
          ),
          reason: path,
        );
      }
      const res = 'android/app/src/main/res';
      expect(
        File('$res/drawable-night/launch_background.xml').readAsStringSync(),
        contains('@color/launch_background'),
      );
      expect(
        File('$res/values-v31/styles.xml').readAsStringSync(),
        contains('android:windowSplashScreenBackground'),
      );
      final tokens = File('lib/theme/tokens.gen.dart').readAsStringSync();
      for (final (mode, suffix) in [('Light', ''), ('Dark', '-night')]) {
        final color = RegExp(r'bg = Color\(0xff([0-9a-f]{6})\)')
            .firstMatch(tokens.split('class Sh${mode}Tokens').last)!
            .group(1);
        expect(
          File('$res/values$suffix/styles.xml').readAsStringSync(),
          contains('>#$color<'),
        );
      }
    },
  );

  test('native pagination uses the owning viewport', () {
    for (final file in Directory(
      'lib',
    ).listSync(recursive: true).whereType<File>()) {
      if (file.path.endsWith('.dart')) {
        expect(
          file.readAsStringSync(),
          isNot(matches(RegExp(r'shrinkWrap\s*:\s*true'))),
          reason: file.path,
        );
      }
    }
  });
  test(
    'all four protected image consumers use memory-only scoped decoding',
    () {
      for (final path in [
        'lib/features/wiki/revision_image.dart',
        'lib/platform/memory_preview.dart',
        'lib/features/catalog/catalog.dart',
        'lib/features/community/posts.dart',
      ]) {
        final source = File(path).readAsStringSync();
        expect(source, contains('ShScopedImage('), reason: path);
        expect(source, contains('DeliveryPurpose.memoryOnly'), reason: path);
        expect(
          source,
          isNot(matches(RegExp(r'Image\.memory\(|MemoryImage\('))),
          reason: path,
        );
      }
    },
  );
  test('features cannot call platform channels or vendor SDKs', () {
    final forbidden = RegExp(
      r'\b(?:MethodChannel|EventChannel|BasicMessageChannel|FirebaseMessaging|PushManager|JPush|MiPushClient|HmsMessaging|OneSignal|OpenFilex|SharePlus)\b'
      r'|platform_bridge\.gen\.dart'
      r'|package:(?:[a-z0-9_]*(?:push|messaging|apns|fcm|onesignal)[a-z0-9_]*|firebase_core|flutter_local_notifications|open_filex|share_plus)/',
    );
    for (final example in [
      'const MethodChannel("raw")',
      'EventChannel("raw")',
      "import 'package:vendor_push_sdk/notifications.dart';",
      "import '../platform/platform_bridge.gen.dart';",
    ]) {
      expect(forbidden.hasMatch(example), isTrue);
    }
    for (final file in Directory(
      'lib/features',
    ).listSync(recursive: true).whereType<File>()) {
      if (!file.path.endsWith('.dart')) continue;
      final source = file.readAsStringSync();
      expect(source, isNot(matches(forbidden)), reason: file.path);
    }
  });

  test('features only use the shared transport', () {
    expect(Api.specVersion, startsWith('3.1.'));
    expect(ViolationCategory.values, hasLength(24));
    final forbidden = RegExp(
      r"""(?:import|export)\s+['"](?:package:(?:dio|http)/|dart:io)|\bHttpClient\b|Image\.network\(|NetworkImage\(""",
    );
    final files = Directory('lib/features')
        .listSync(recursive: true)
        .whereType<File>()
        .where((f) => f.path.endsWith('.dart'));
    expect(files, isNotEmpty);
    for (final file in files) {
      expect(
        forbidden.hasMatch(file.readAsStringSync()),
        isFalse,
        reason: file.path,
      );
    }
  });
}
