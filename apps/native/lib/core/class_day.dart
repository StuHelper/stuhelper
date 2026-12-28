import 'package:timezone/data/latest_10y.dart' as data;
import 'package:timezone/timezone.dart' as tz;

import '../api/generated/api.dart';

// The UI isolate formats lesson times. Initialize its database after the
// first schedule response, outside build(). Even an empty upcoming schedule
// may contain lessons that ended earlier today.
Future<NextClassDay> loadClassDay(ApiClient api, String school) async {
  final day = await api.getMyNextClassDay(school: school);
  ensureTimeZones(day.timeZone);
  return day;
}

void ensureTimeZones(String zone) {
  if (zone.isNotEmpty && !tz.timeZoneDatabase.isInitialized) {
    data.initializeTimeZones();
  }
}

DateTime classLocalTime(DateTime instant, String zone) {
  if (zone.isNotEmpty && tz.timeZoneDatabase.isInitialized) {
    try {
      return tz.TZDateTime.from(instant, tz.getLocation(zone));
    } on tz.LocationNotFoundException {
      // Keep lessons readable even if the school supplied an unknown zone.
    }
  }
  return instant.toLocal();
}
