import 'package:timezone/data/latest_10y.dart' as data;
import 'package:timezone/timezone.dart' as tz;

import '../api/generated/api.dart';

// The UI isolate formats lesson times. Initialize its database after the
// first schedule response, outside build(). Even an empty upcoming schedule
// may contain lessons that ended earlier today.
Future<NextClassDay> loadClassDay(ApiClient api, String school) async {
  final day = await api.getMyNextClassDay(school: school);
  if (day.timeZone.isNotEmpty && !tz.timeZoneDatabase.isInitialized) {
    data.initializeTimeZones();
  }
  return day;
}
