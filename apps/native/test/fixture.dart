import 'package:stuhelper_native/platform/secure_vault.dart';
import 'package:stuhelper_native/platform/auth_launcher.dart';

class MemoryVault implements SecureVault {
  String? value;
  @override
  Future<void> clear() async {
    value = null;
  }

  @override
  Future<void> write(String refresh) async {
    value = refresh;
  }

  @override
  Future<String?> read() async => value;
}

class TestBrowser implements ExternalAuthLauncher, DeepLinkReceiver {
  late Uri opened;
  @override
  Future<void> open(Uri uri) async {
    opened = uri;
  }

  @override
  Stream<Uri> get links => const Stream.empty();
}
