part of 'schedule.dart';

bool _structured(ClassSchedule m) {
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

String _meetingTime(BuildContext c, ClassSchedule m) {
  if (m.timeText.isNotEmpty || !_structured(m)) return m.timeText;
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

// Civil dates have no time or UTC offset. Calendar arithmetic at UTC midnight
// keeps a daylight-saving transition from moving an ISO weekday or week.
DateTime? _calendarDate(String? raw) {
  if (raw == null || !RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(raw)) return null;
  final value = DateTime.tryParse('${raw}T00:00:00Z');
  return value?.toIso8601String().substring(0, 10) == raw ? value : null;
}

typedef _Lesson = ({ScheduleItem item, ClassSchedule meeting});

class _WeekData {
  _WeekData(ScheduleResponse schedule, NextClassDay? next) {
    final timetable = schedule.timetable;
    for (final p in timetable?.periods ?? const <TimetablePeriod>[]) {
      if (p.number < 1 || p.number > 30) continue;
      periods[p.number] = p;
      if (p.number > last) last = p.number;
    }
    for (final item in schedule.items) {
      if (item.meetings.isEmpty) pending.add(item);
      for (final m in item.meetings) {
        if (!_structured(m)) {
          pending.add(item);
          continue;
        }
        slots.add((item: item, meeting: m));
        if (m.weekday! > 5) days = 7;
        if (m.endPeriod! > last) last = m.endPeriod!;
        for (final w in m.weeks) {
          if (w > maxWeek) maxWeek = w;
        }
      }
    }
    final start = _calendarDate(timetable?.weekOneStart);
    if (timetable == null ||
        start == null ||
        start.weekday != DateTime.monday) {
      return;
    }
    first = start;
    DateTime? date;
    if (next?.timeZone == timetable.timezone) {
      date = _calendarDate(next?.todayDate);
    }
    if (date == null && tz.timeZoneDatabase.isInitialized) {
      try {
        final now = tz.TZDateTime.now(tz.getLocation(timetable.timezone));
        date = DateTime.utc(now.year, now.month, now.day);
      } on tz.LocationNotFoundException {
        // A missing time zone must not hide a usable periods-only schedule.
      }
    }
    if (date == null) return;
    final elapsed = date.difference(start).inDays;
    if (elapsed < 0) return;
    if (elapsed >= maxWeek * 7) {
      current = maxWeek;
      return;
    }
    current = elapsed ~/ 7 + 1;
    today = elapsed % 7 + 1;
  }

  final periods = <int, TimetablePeriod>{};
  final slots = <_Lesson>[];
  final pending = <ScheduleItem>{};
  int days = 5, last = 1, current = 1, maxWeek = 16;
  int? today;
  DateTime? first;
}

class _WeekGrid extends StatelessWidget {
  const _WeekGrid(this.data, this.week, this.filter, this.school);
  final _WeekData data;
  final int week, filter;
  final String school;

  @override
  Widget build(BuildContext c) {
    final locale = Localizations.localeOf(c).toString();
    final weekday = DateFormat.E(locale);
    final date = DateFormat.Md(locale);
    final number = NumberFormat.decimalPattern(locale);
    final days = filter == 0
        ? [for (var d = 1; d <= data.days; d++) d]
        : [filter];
    final shown = <(int, int), List<_Lesson>>{};
    final continued = <(int, int)>{};
    final ids =
        data.slots.map((s) => s.item.enrollment.courseId).toSet().toList()
          ..sort();
    final colors = c.dark
        ? [
            ShDarkTokens.cBlue,
            ShDarkTokens.cOrange,
            ShDarkTokens.cPurple,
            ShDarkTokens.cGreen,
          ]
        : [
            ShLightTokens.cBlue,
            ShLightTokens.cOrange,
            ShLightTokens.cPurple,
            ShLightTokens.cGreen,
          ];
    for (final lesson in data.slots) {
      final m = lesson.meeting;
      if (!days.contains(m.weekday) || !m.weeks.contains(week)) continue;
      (shown[(m.weekday!, m.startPeriod!)] ??= []).add(lesson);
      for (var p = m.startPeriod! + 1; p <= m.endPeriod!; p++) {
        continued.add((m.weekday!, p));
      }
    }
    String dayLabel(int d) => weekday.format(DateTime.utc(2024, 1, d));
    bool today(int d) => data.current == week && data.today == d;
    Widget label(String title, String? subtitle, {bool current = false}) =>
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 6),
          child: Column(
            children: [
              Text(
                title,
                style: TextStyle(
                  fontWeight: FontWeight.w700,
                  color: current ? c.accent : null,
                ),
              ),
              if (subtitle != null)
                Text(
                  subtitle,
                  style: TextStyle(
                    fontSize: ShSharedTokens.textXs,
                    color: c.secondary,
                  ),
                ),
            ],
          ),
        );
    Widget entry(_Lesson lesson) {
      final (:item, :meeting) = lesson;
      final start = meeting.startPeriod!, end = meeting.endPeriod!;
      final from = data.periods[start]?.start, until = data.periods[end]?.end;
      final location = meeting.location.isEmpty
          ? c.tr('common.notProvided')
          : meeting.location;
      final range = {'start': number.format(start), 'end': number.format(end)};
      final color =
          colors[ids.indexOf(item.enrollment.courseId) % colors.length];
      void open() => openTarget(c, 'course', item.courseShortCode, school);
      return Semantics(
        label: c.tr('schedule.lessonLabel', {
          ...range,
          'course': item.courseName,
          'day': dayLabel(meeting.weekday!),
          'location': location,
        }),
        button: true,
        onTap: open,
        excludeSemantics: true,
        child: InkWell(
          onTap: open,
          child: Container(
            margin: const EdgeInsets.all(2),
            padding: const EdgeInsets.all(6),
            decoration: BoxDecoration(
              color: color.withValues(alpha: .13),
              border: BorderDirectional(
                start: BorderSide(color: color, width: 3),
              ),
              borderRadius: BorderRadius.circular(ShSharedTokens.radiusXs),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.courseName,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
                Text(location),
                Text(c.tr('schedule.periodsRange', range)),
                if (from != null && until != null)
                  Text('$from–$until', textDirection: TextDirection.ltr),
              ],
            ),
          ),
        ),
      );
    }

    if (data.slots.isEmpty) return Text(c.tr('schedule.noLessonsThisWeek'));
    return StackList([
      ShCard(
        LayoutBuilder(
          builder: (c, bounds) {
            final scale = MediaQuery.textScalerOf(c).scale(12) / 12;
            final axis = 52 * scale;
            final minimum = axis + days.length * (118 * scale);
            return SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: SizedBox(
                width: bounds.maxWidth > minimum ? bounds.maxWidth : minimum,
                child: DefaultTextStyle.merge(
                  style: const TextStyle(fontSize: ShSharedTokens.textSm),
                  child: Table(
                    columnWidths: {0: FixedColumnWidth(axis)},
                    border: TableBorder(
                      horizontalInside: BorderSide(
                        color: Theme.of(c).dividerColor,
                      ),
                    ),
                    children: [
                      TableRow(
                        children: [
                          const SizedBox.shrink(),
                          for (final day in days)
                            label(
                              dayLabel(day),
                              data.first == null
                                  ? null
                                  : date.format(
                                      data.first!.add(
                                        Duration(
                                          days: (week - 1) * 7 + day - 1,
                                        ),
                                      ),
                                    ),
                              current: today(day),
                            ),
                        ],
                      ),
                      for (var p = 1; p <= data.last; p++)
                        TableRow(
                          children: [
                            label(number.format(p), data.periods[p]?.start),
                            for (final day in days)
                              TableCell(
                                verticalAlignment:
                                    TableCellVerticalAlignment.intrinsicHeight,
                                child: Container(
                                  constraints: const BoxConstraints(
                                    minHeight: ShSharedTokens.controlMain,
                                  ),
                                  decoration: BoxDecoration(
                                    color: today(day) ? c.soft : null,
                                    border: continued.contains((day, p))
                                        ? BorderDirectional(
                                            start: BorderSide(
                                              color: c.soft,
                                              width: 3,
                                            ),
                                          )
                                        : null,
                                  ),
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.stretch,
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      for (final lesson
                                          in shown[(day, p)] ??
                                              const <_Lesson>[])
                                        entry(lesson),
                                    ],
                                  ),
                                ),
                              ),
                          ],
                        ),
                    ],
                  ),
                ),
              ),
            );
          },
        ),
        inset: 4,
      ),
      if (shown.isEmpty) Text(c.tr('schedule.noLessonsThisWeek')),
    ]);
  }
}
