import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';

void main() {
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
