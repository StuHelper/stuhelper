import 'dart:async';

import 'package:intl/intl.dart' show DateFormat, NumberFormat;

import '../../core/class_day.dart';
import '../../core/pinned_grid.dart';
import '../../api/binary.gen.dart';
import '../../core/ui.dart';
import '../campus/directory.dart';
import '../catalog/catalog.dart';

part 'enroll.dart';
part 'week.dart';

String _dayCaption(BuildContext c, NextClassDay day) {
  if (day.state == NextClassDayState.empty) return c.tr('schedule.noUpcoming');
  if (day.state != NextClassDayState.available || day.date == null) {
    return c.tr('schedule.nextUnavailable');
  }
  final locale = Localizations.localeOf(c).toString();
  final clock = DateFormat.Hm(locale);
  String time(DateTime instant) =>
      clock.format(classLocalTime(instant, day.timeZone));
  return [
    DateFormat.MMMEd(locale).format(DateTime.parse(day.date!)),
    for (final lesson in day.items)
      [
        '\u2066${time(lesson.startsAt)}\u200e–\u200e${time(lesson.endsAt)}\u2069',
        c.tr('schedule.periodsRange', {
          'start': lesson.startPeriod,
          'end': lesson.endPeriod,
        }),
        lesson.courseName,
        lesson.location,
        ...lesson.teachers.map((t) => t.name),
      ].where((v) => v.isNotEmpty).join(' · '),
  ].join('\n');
}

Widget schedule(BuildContext c) => ValueListenableBuilder(
  valueListenable: c.session.foreground,
  builder: (c, active, _) => active && c.session.member
      ? _Schedule(c.school)
      : const SizedBox.shrink(),
);

class _Schedule extends StatefulWidget {
  const _Schedule(this.school);
  final String school;
  @override
  State<_Schedule> createState() => _ScheduleState();
}

class _ScheduleState extends State<_Schedule> {
  String? term;
  int? week;
  int filter = 0;
  bool grid = true;
  bool choosingWeek = false;
  bool writing = false;

  @override
  Widget build(BuildContext c) {
    final school = widget.school;
    final s = c.session;
    return StackList([
      campusSchoolChoice(c, 'schedule'),
      for (final e in c.entries(MobileSlot.scheduleActions))
        ShCard(c.slotRow(e), inset: 0),
      Load(
        () async {
          Future<({NextClassDay? day, Object? error})> upcoming() async {
            try {
              return (day: await loadClassDay(s.api, school), error: null);
            } catch (e) {
              if (statusOf(e) == 401 || statusOf(e) == 403 || e is StateError) {
                rethrow;
              }
              return (day: null, error: e);
            }
          }

          try {
            return await (s.api.listTerms(school: school), upcoming()).wait;
          } on ParallelWaitError<Object, (AsyncError?, AsyncError?)> catch (e) {
            final failure = e.errors.$1 ?? e.errors.$2!;
            Error.throwWithStackTrace(failure.error, failure.stackTrace);
          }
        },
        (data, refresh) {
          final (rows, result) = data;
          final terms = rows ?? const <Term>[];
          final today =
              result.day?.todayDate ??
              DateFormat(
                'yyyy-MM-dd',
                'en',
              ).format(classLocalTime(c.displayTime, result.day?.timeZone ?? ''));
          final requested = term ?? c.param('term_id');
          final selected =
              terms.where((t) => t.id == requested).firstOrNull ??
              terms
                  .where(
                    (t) =>
                        t.status == TermStatus.active &&
                        t.startsOn.compareTo(today) <= 0 &&
                        t.endsOn.compareTo(today) >= 0,
                  )
                  .firstOrNull ??
              terms
                  .where(
                    (t) =>
                        t.startsOn.compareTo(today) <= 0 &&
                        t.endsOn.compareTo(today) >= 0,
                  )
                  .firstOrNull ??
              terms.firstOrNull;
          return StackList([
            if (result.day case final day?)
              Tile(
                c.tr('schedule.nextClassDay'),
                caption: _dayCaption(c, day),
                menu: IconButton(
                  icon: const ShIcon(ShIconName.refreshCw),
                  onPressed: refresh,
                  tooltip: c.tr('common.refresh'),
                ),
              )
            else
              ShErrorCard(result.error!, refresh),
            if (selected == null)
              Text(c.tr('common.empty'))
            else ...[
              Semantics(
                label: c.tr('schedule.term'),
                child: ShPillBar(
                  {for (final t in terms) t.id: t.name},
                  selected.id,
                  (value) {
                    if (writing || value == selected.id) return;
                    setState(() {
                      term = value;
                      week = null;
                      choosingWeek = false;
                    });
                  },
                ),
              ),
              Load(
                key: ValueKey((school, selected.id)),
                () async {
                  final response = await s.api.getMySchedule(
                    school: school,
                    termId: selected.id,
                  );
                  ensureTimeZones(response.timetable?.timezone ?? '');
                  return response;
                },
                (response, _) =>
                    _body(c, selected.id, response, result.day, refresh),
              ),
            ],
          ]);
        },
      ),
    ]);
  }

  Widget _body(
    BuildContext c,
    String selectedTerm,
    ScheduleResponse response,
    NextClassDay? next,
    VoidCallback reload,
  ) {
    final s = c.session;
    final school = widget.school;
    final locale = Localizations.localeOf(c).toString();
    final weekday = DateFormat.E(locale);
    final number = NumberFormat.decimalPattern(locale);
    final data = _WeekData(response, next, c.displayTime);
    final selectedWeek = (week ?? data.current).clamp(1, data.maxWeek);
    final visible = (grid ? data.pending : response.items)
        .where(
          (item) =>
              filter == 0 || item.meetings.any((m) => m.weekday == filter),
        )
        .toList();
    void changed(String key) {
      if (!mounted) return;
      c.toast(key);
      reload();
      s.homeRefresh.value++;
    }

    final generation = s.sensitive.value;
    bool current() =>
        mounted &&
        s.foreground.value &&
        s.member &&
        generation == s.sensitive.value &&
        school == s.http.school;
    return StackList([
      Semantics(
        label: c.tr('schedule.weekdayFilter'),
        child: ShFilterChipBar(
          {
            '0': c.tr('schedule.allDays'),
            for (var day = 1; day <= 7; day++)
              '$day': weekday.format(DateTime.utc(2024, 1, day)),
          },
          '$filter',
          (v) => setState(() => filter = int.parse(v)),
          wrap: true,
        ),
      ),
      Wrap(
        spacing: 8,
        children: [
          if (!s.closing)
            Run(
              c.tr('schedule.addCourse'),
              () => _addCourse(
                c,
                school,
                selectedTerm,
                () => changed('academic.offerings.added'),
              ),
              filled: true,
            ),
          if (response.timetable != null)
            Run.export(c.tr('schedule.exportIcs'), (intent) async {
              await s.http.download(
                BinaryEndpoint.exportMyScheduleIcs.template.replaceFirst(
                  '{term_id}',
                  Uri.encodeComponent(selectedTerm),
                ),
                'text/calendar',
                s.files,
                userAction: intent,
              );
              if (c.mounted && current()) c.toast('schedule.exported');
            }, key: ValueKey(selectedTerm)),
        ],
      ),
      if (response.timetable == null) Text(c.tr('schedule.noTimetable')),
      ShPillBar(
        {'grid': c.tr('schedule.viewGrid'), 'list': c.tr('schedule.viewList')},
        grid ? 'grid' : 'list',
        (value) => setState(() => grid = value == 'grid'),
      ),
      if (response.items.isEmpty)
        Text(c.tr('schedule.empty'))
      else ...[
        if (grid) ...[
          Row(
            children: [
              IconButton(
                tooltip: c.tr('schedule.prevWeek'),
                onPressed: selectedWeek <= 1
                    ? null
                    : () => setState(() => week = selectedWeek - 1),
                icon: const ShIcon(ShIconName.chevronLeft),
              ),
              Expanded(
                child: TextButton.icon(
                  onPressed: () => setState(() => choosingWeek = !choosingWeek),
                  iconAlignment: IconAlignment.end,
                  icon: RotatedBox(
                    quarterTurns: choosingWeek ? 2 : 0,
                    child: const ShIcon(ShIconName.chevronDown),
                  ),
                  label: Text(
                    c.tr('schedule.week', {
                      'week': number.format(selectedWeek),
                    }),
                    textAlign: TextAlign.center,
                    style: const TextStyle(fontWeight: FontWeight.w500),
                  ),
                ),
              ),
              IconButton(
                tooltip: c.tr('schedule.nextWeek'),
                onPressed: selectedWeek >= data.maxWeek
                    ? null
                    : () => setState(() => week = selectedWeek + 1),
                icon: const ShIcon(ShIconName.chevronRight),
              ),
            ],
          ),
          if (choosingWeek)
            ShPillBar(
              {
                for (var i = 1; i <= data.maxWeek; i++)
                  '$i': c.tr('schedule.week', {'week': number.format(i)}),
              },
              '$selectedWeek',
              (value) => setState(() {
                week = int.parse(value);
                choosingWeek = false;
              }),
            ),
          if (selectedWeek != data.current)
            TextButton(
              onPressed: () => setState(() => week = null),
              child: Text(c.tr('schedule.currentWeek')),
            ),
          _WeekGrid(data, selectedWeek, filter, school),
          if (visible.isNotEmpty) ShSectionHeader(c.tr('schedule.unscheduled')),
        ] else if (visible.isEmpty)
          Text(c.tr('common.empty')),
        for (final item in visible)
          Tile(
            item.courseName,
            key: ValueKey(item.enrollment.id),
            caption: [
              [
                item.courseCode,
                item.className,
                c.tr('schedule.source.${item.enrollment.source.value}'),
              ].where((s) => s.isNotEmpty).join(' · '),
              item.enrollment.teachers.map((t) => t.name).join(' · '),
              for (final m in item.meetings)
                if ((!grid || !hasMeetingTime(m)) &&
                    (filter == 0 || m.weekday == filter))
                  [
                    meetingTime(c, m),
                    m.location,
                  ].where((s) => s.isNotEmpty).join(' · '),
            ].where((s) => s.isNotEmpty).join('\n'),
            onTap: () => openTarget(c, 'course', item.courseShortCode, school),
            actions: [
              if (item.enrollment.source == UserEnrollmentSource.manual)
                Run(c.tr('schedule.drop'), () async {
                  if (writing || !current()) return;
                  writing = true;
                  try {
                    final ok = await _confirmDrop(
                      c,
                      item.courseName,
                      generation,
                    );
                    if (!ok || !current()) return;
                    await s.api.deleteMyEnrollment(id: item.enrollment.id);
                    if (current()) changed('academic.offerings.removed');
                  } finally {
                    writing = false;
                  }
                }),
            ],
          ),
      ],
    ]);
  }
}

Future<bool> _confirmDrop(BuildContext c, String name, int generation) async {
  final s = c.session;
  return await showDialog<bool>(
        context: c,
        builder: (d) => ValueListenableBuilder(
          valueListenable: s.sensitive,
          builder: (d, value, _) => AlertDialog(
            scrollable: true,
            content: Text(
              value == generation
                  ? d.tr('schedule.dropConfirm', {'name': name})
                  : d.tr('error.forbidden'),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(d, false),
                child: Text(d.tr('common.cancel')),
              ),
              if (value == generation)
                FilledButton(
                  onPressed: () => Navigator.pop(d, true),
                  child: Text(d.tr('common.confirm')),
                ),
            ],
          ),
        ),
      ) ??
      false;
}
