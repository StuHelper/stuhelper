import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';

void main() {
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
