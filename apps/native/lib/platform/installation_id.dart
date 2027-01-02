import 'dart:io';
import 'dart:math';

import 'package:path_provider/path_provider.dart';

// Per-install random value. Never read hardware identifiers or user data.
Future<String?>? _pending;
Future<String?> installationId() => _pending ??= _loadInstallationId();

Future<String?> _loadInstallationId() async {
  try {
    final dir = await getApplicationSupportDirectory();
    final file = File('${dir.path}/installation-id');
    if (await file.exists()) {
      final value = await file.readAsString();
      if (RegExp(r'^[a-f0-9]{32}$').hasMatch(value)) return value;
    }
    final random = Random.secure();
    final value = List.generate(
      16,
      (_) => random.nextInt(256).toRadixString(16).padLeft(2, '0'),
    ).join();
    await file.writeAsString(value, flush: true);
    return value;
  } catch (_) {
    return null; // Server applies the stricter anonymous-device quota.
  }
}
