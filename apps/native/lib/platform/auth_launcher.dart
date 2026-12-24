import 'package:app_links/app_links.dart';
import 'package:url_launcher/url_launcher.dart';

abstract interface class ExternalAuthLauncher {
  Future<void> open(Uri uri);
}

abstract interface class DeepLinkReceiver {
  Stream<Uri> get links;
}

class SystemBrowser implements ExternalAuthLauncher, DeepLinkReceiver {
  @override
  Stream<Uri> get links => AppLinks().uriLinkStream;

  @override
  Future<void> open(Uri uri) async {
    if (!await launchUrl(uri, mode: LaunchMode.externalApplication)) {
      throw StateError('Browser unavailable');
    }
  }
}
