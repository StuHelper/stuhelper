import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

export 'delegate.gen.dart';

extension Translations on BuildContext {
  String tr(String key, [Map<String, Object?> params = const {}]) {
    final map = Localizations.of<Map<String, String>>(
      this,
      Map<String, String>,
    )!;
    final text = map[key] ?? key;
    return text.replaceAllMapped(
      RegExp(r'\{([^}]+)\}'),
      (m) => params[m[1]]?.toString() ?? m[0]!,
    );
  }

  String date(DateTime time) =>
      DateFormat.yMMMd(Localizations.localeOf(this).toString())
          .add_Hm()
          .format(time.toLocal());
}
