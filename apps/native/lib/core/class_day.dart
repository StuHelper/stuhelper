import 'package:intl/intl.dart' show DateFormat, NumberFormat;

import 'ui.dart';

import 'package:timezone/data/latest_10y.dart' as data;
import 'package:timezone/timezone.dart' as tz;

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

bool hasMeetingTime(ClassSchedule m) {
  final day = m.weekday ?? 0,
      start = m.startPeriod ?? 0,
      end = m.endPeriod ?? 0;
  return day >= 1 &&
      day <= 7 &&
      start >= 1 &&
      start <= end &&
      end <= 30 &&
      m.weeks.isNotEmpty &&
      m.weeks.length <= 60 &&
      m.weeks.every((w) => w >= 1 && w <= 60);
}

String meetingTime(BuildContext c, ClassSchedule m) {
  if (m.timeText.isNotEmpty || !hasMeetingTime(m)) return m.timeText;
  final locale = Localizations.localeOf(c).toString();
  final number = NumberFormat.decimalPattern(locale);
  return [
    DateFormat.E(locale).format(DateTime.utc(2024, 1, m.weekday!)),
    c.tr('schedule.periodsRange', {
      'start': number.format(m.startPeriod),
      'end': number.format(m.endPeriod),
    }),
    c.tr('schedule.weeksLabel', {
      'weeks': m.weeks.map(number.format).join(', '),
    }),
  ].join(' · ');
}
