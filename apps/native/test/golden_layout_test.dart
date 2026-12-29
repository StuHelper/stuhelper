import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/core/ui.dart';

import 'golden_test.dart' show journey, loadGoldenFonts, viewport;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadGoldenFonts);
  for (final locale in dictionaries.keys) {
    final tag = locale.toLanguageTag();
    for (final size in const [Size(320, 760), Size(812, 375)]) {
      testWidgets('$tag ${size.width} system 150%', (t) async {
        viewport(t, size, 1.5);
        await journey(t, locale, ThemeMode.system);
      });
    }
  }
}
