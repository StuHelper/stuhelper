import 'package:intl/intl.dart';
import 'package:timezone/data/latest.dart' as data;
import 'package:timezone/timezone.dart' as tz;

import '../../core/ui.dart';
import '../catalog/catalog.dart';

Widget home(BuildContext c) => _Home(c.session);

class _Home extends StatefulWidget {
  const _Home(this.session);
  final SessionController session;
  @override
  State<_Home> createState() => _HomeState();
}

class _HomeState extends State<_Home> {
  late final s = widget.session;
  int revision = 0;
  bool prompted = false;
  bool picking = false;
  @override
  void initState() {
    super.initState();
    s.foreground.addListener(resume);
  }

  void resume() {
    if (s.foreground.value) s.homeRefresh.value++;
  }

  @override
  void dispose() {
    s.foreground.removeListener(resume);
    super.dispose();
  }

  @override
  Widget build(BuildContext c) {
    final school = s.http.school;
    final ready = s.member && school.isNotEmpty;
    final intent = s.pendingIntent;
    if (s.member &&
        school.isEmpty &&
        !s.loadingSchools &&
        s.schools.length > 1 &&
        !picking &&
        (!prompted ||
            intent != null &&
                c.meta(intent.route).needsSchool(s, intent.school))) {
      picking = true;
      WidgetsBinding.instance.addPostFrameCallback((_) async {
        if (mounted && ModalRoute.of(c)!.isCurrent) {
          prompted = true;
          await ShSchoolPickerSheet.open(c);
        }
        picking = false;
      });
    }
    final tiles = [
      for (final (name, icon) in const [
        ('recentCourses', Icons.history),
        ('compare', Icons.compare_arrows),
        ('groups', Icons.groups_outlined),
      ])
        if (c.enabled(name))
          ShIconTile(
            name == 'recentCourses'
                ? c.tr('browse.recentlyViewed')
                : c.title(name),
            icon,
            () => c.visit(name),
          ),
      for (final item in c.entries(MobileSlot.homeServices))
        ShIconTile(
          c.slotTitle(item),
          item.icon.data,
          () => c.visit(item.route, item.params),
        ),
    ];
    return ShPageScaffold(
      root: 'campus',
      title: c.title('campus'),
      onRefresh: () async {
        setState(() => revision++);
        await s.refreshUnread();
      },
      slivers: [
        if (!ready)
          box(accessPrompt(c, c.enabled('schedule') ? 'schedule' : 'auth')),
        if (ready && c.allowed('schedule'))
          box(
            ValueListenableBuilder(
              valueListenable: s.homeRefresh,
              builder: (_, tick, _) => Load(
                key: ValueKey((tick, revision, school)),
                () => s.api.getMyNextClassDay(school: school),
                (day, reload) => _DayCard(day, reload),
              ),
            ),
          ),
        if (c.allowed('notifications'))
          box(
            ValueListenableBuilder(
              valueListenable: s.unreadError,
              builder: (_, error, _) => error == null
                  ? const SizedBox.shrink()
                  : ShCompactRow(
                      c.tr(error),
                      icon: Icons.notifications_none,
                      trailing: Run(c.tr('common.retry'), s.refreshUnread),
                    ),
            ),
          ),
        if (c.allowed('notifications'))
          box(
            ValueListenableBuilder(
              valueListenable: s.unreadCount,
              builder: (_, count, _) => count == 0
                  ? const SizedBox.shrink()
                  : ShCard(
                      ShCompactRow(
                        c.tr('notifications.unreadCount', {'count': count}),
                        icon: Icons.notifications_none,
                        onTap: () => c.visit('notifications'),
                      ),
                      color: c.soft,
                      inset: 0,
                    ),
            ),
          ),
        if (tiles.isNotEmpty)
          box(
            ShCard(
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  for (final tile in tiles.take(4)) Expanded(child: tile),
                ],
              ),
              inset: 4,
            ),
          ),
        if (ready && c.allowed('courses'))
          box(
            Load(
              key: ValueKey(('courses', revision)),
              () => s.api.listSchoolCourses(
                school: school,
                limit: 3,
                sort: ListSchoolCoursesSort.recent,
              ),
              (page, _) => _summary(c, 'catalog.recent', 'courses', [
                for (final x in page.items)
                  ShCompactRow(
                    x.name,
                    caption: [
                      x.courseCode,
                      ...x.teachers.map((t) => t.name),
                    ].join(' · '),
                    onTap: () => openTarget(c, 'course', x.shortCode, school),
                  ),
              ]),
            ),
          ),
        if (ready && c.allowed('resources'))
          box(
            Load(
              key: ValueKey(('resources', revision)),
              () => s.api.browseResources(school: school, limit: 2),
              (page, _) => _summary(c, 'resources.title', 'resources', [
                for (final x in page.items)
                  ShCompactRow(
                    x.version.title,
                    icon: Icons.description_outlined,
                    caption: x.courseName,
                    onTap: () => openTarget(c, 'resource', x.shortCode, school),
                  ),
              ]),
            ),
          ),
        if (ready && c.allowed('community'))
          box(
            Load(
              key: ValueKey(('community', revision)),
              () => s.api.listCommunityPosts(school: school, limit: 2),
              (page, _) => _summary(c, 'community.title', 'square', [
                for (final x in page.items.whereType<CommunityPostObject>())
                  ShCompactRow(
                    x.title,
                    caption: x.body,
                    onTap: () => openTarget(c, 'post', x.shortCode, school),
                  ),
              ]),
            ),
          ),
      ],
    );
  }

  Widget _summary(
    BuildContext c,
    String title,
    String route,
    List<Widget> rows,
  ) => rows.isEmpty
      ? const SizedBox.shrink()
      : Column(
          children: [
            ShSectionHeader(
              c.tr(title),
              action: IconButton(
                tooltip: c.title(route),
                onPressed: () => c.visit(route),
                icon: const Icon(Icons.chevron_right),
              ),
            ),
            ShCard(Column(children: rows), inset: 0),
          ],
        );
}

final _location = () {
  data.initializeTimeZones();
  return tz.getLocation;
}();

class _DayCard extends StatefulWidget {
  const _DayCard(this.day, this.reload);
  final NextClassDay day;
  final VoidCallback reload;
  @override
  State<_DayCard> createState() => _DayCardState();
}

class _DayCardState extends State<_DayCard> {
  String selected = 'today';
  @override
  Widget build(BuildContext c) {
    final day = widget.day;
    final today = selected == 'today';
    final items = today ? day.todayItems : day.tomorrowItems;
    final current = today ? day.todayDate : day.tomorrowDate;
    final next = day.date;
    final locale = Localizations.localeOf(c).toString();
    final showNext =
        day.state == NextClassDayState.available &&
        next != null &&
        next != current &&
        (items.isEmpty || today && day.date != day.todayDate);
    return ShCard(
      Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Wrap(
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ShPillBar(
                {
                  'today': c.tr('home.today'),
                  'tomorrow': c.tr('home.tomorrow'),
                },
                selected,
                (v) => setState(() => selected = v),
              ),
              TextButton.icon(
                onPressed: () => c.visit('schedule'),
                iconAlignment: IconAlignment.end,
                icon: const Icon(Icons.chevron_right),
                label: Text(c.tr('home.weekSchedule')),
              ),
            ],
          ),
          if (current != null)
            Text(
              DateFormat.MMMEd(locale).format(DateTime.parse(current)),
              style: TextStyle(color: c.secondary),
            ),
          if (day.state == NextClassDayState.unavailable)
            ShEmptyState(
              c.tr('schedule.nextUnavailable'),
              icon: Icons.calendar_today_outlined,
              action: TextButton(
                onPressed: widget.reload,
                child: Text(c.tr('common.retry')),
              ),
            )
          else ...[
            if (items.isEmpty) Text(c.tr('home.noClasses')),
            for (final lesson in items) _lesson(c, lesson),
            if (showNext) ...[
              ShSectionHeader(
                c.tr('home.nextDay', {
                  'date': DateFormat.MMMEd(locale).format(DateTime.parse(next)),
                }),
              ),
              for (final lesson in day.items) _lesson(c, lesson),
            ],
            if (day.state == NextClassDayState.empty)
              ShCompactRow(
                c.tr('schedule.noUpcoming'),
                trailing: TextButton(
                  onPressed: () => c.visit('courses'),
                  child: Text(c.tr('schedule.addCourse')),
                ),
              ),
          ],
        ],
      ),
    );
  }

  Widget _lesson(BuildContext c, NextLesson item) {
    final now = DateTime.now();
    final local = tz.TZDateTime.from(
      item.startsAt,
      _location(widget.day.timeZone),
    );
    final clock = DateFormat.Hm(Localizations.localeOf(c).toString())
        .format(local);
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: ShCard(
        Row(
          children: [
            Text(
              clock,
              style: TextStyle(
                fontSize: ShSharedTokens.textTitle,
                fontWeight: FontWeight.w800,
                color: c.accent,
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (item.location.isNotEmpty)
                    Text(
                      item.location,
                      style: const TextStyle(
                        fontWeight: FontWeight.w700,
                        fontSize: ShSharedTokens.textTitle,
                      ),
                    ),
                  Text(
                    [
                      if (!now.isBefore(item.startsAt) &&
                          now.isBefore(item.endsAt))
                        c.tr('home.inClass'),
                      item.courseName,
                      ...item.teachers.map((t) => t.name),
                    ].join(' · '),
                    style: TextStyle(color: c.secondary),
                  ),
                ],
              ),
            ),
          ],
        ),
        color: c.soft,
        onTap: () => openTarget(
          c,
          'course',
          item.courseShortCode,
          c.session.http.school,
        ),
      ),
    );
  }
}
