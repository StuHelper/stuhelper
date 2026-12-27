import 'dart:async';

import 'package:intl/intl.dart';
import 'package:timezone/timezone.dart' as tz;

import '../../core/class_day.dart';
import '../../core/ui.dart';
import '../catalog/catalog.dart';
import 'visits.dart';

Widget home(BuildContext c) => _Home(c.session);

class _Home extends StatefulWidget {
  const _Home(this.session);
  final SessionController session;
  @override
  State<_Home> createState() => _HomeState();
}

// Each section has its own request and result. A shared refusal only groups
// the actions in the UI, never the permissions or the successful responses.
class _Section<T extends Object> {
  _Section(this.route, this.fetch);

  final String route;
  final Future<T> Function(String school) fetch;
  Future<T>? request;
  T? value;
  Object? error;
  bool interrupted = false;

  Object? get condition {
    if (statusOf(error) != 403) return null;
    final meta = problemMeta(error);
    if (meta == null) return problemKey(error);
    final missing = meta.eligibilityMissing.toSet().toList()..sort();
    return (
      problemKey(error),
      missing.join(','),
      meta.entitlementFeature,
      meta.readingSlug,
    );
  }
}

class _HomeState extends State<_Home> {
  late final s = widget.session;
  late final school = s.http.school;
  late final schoolEpoch = s.schoolEpoch;
  late final sessionEpoch = s.sessionEpoch;
  late final schedule = _Section(
    'schedule',
    (slug) => loadClassDay(s.api, slug),
  );
  late final courses = _Section(
    'courses',
    (slug) => s.api.listSchoolCourses(
      school: slug,
      limit: 3,
      sort: ListSchoolCoursesSort.recent,
    ),
  );
  late final resources = _Section(
    'resources',
    (slug) => s.api.browseResources(school: slug, limit: 2),
  );
  late final community = _Section(
    'community',
    (slug) => s.api.listCommunityPosts(school: slug, limit: 2),
  );
  late final sections = [schedule, courses, resources, community];
  bool prompted = false;
  bool picking = false;
  bool visible = false;

  bool get ready =>
      mounted &&
      s.member &&
      school.isNotEmpty &&
      sessionEpoch == s.sessionEpoch &&
      schoolEpoch == s.schoolEpoch;

  @override
  void initState() {
    super.initState();
    s.foreground.addListener(resume);
    s.homeRefresh.addListener(refreshDay);
    s.sensitive.addListener(clear);
    s.reconfirmed.addListener(recover);
    if (ready) {
      for (final section in sections) {
        unawaited(load(section));
      }
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    visible =
        TickerMode.valuesOf(context).enabled &&
        ModalRoute.isCurrentOf(context) != false;
    recover();
  }

  @override
  void dispose() {
    s.foreground.removeListener(resume);
    s.homeRefresh.removeListener(refreshDay);
    s.sensitive.removeListener(clear);
    s.reconfirmed.removeListener(recover);
    super.dispose();
  }

  void clear() {
    setState(() {
      for (final section in sections) {
        if (section.value != null) {
          section.value = null;
          section.interrupted = true;
        }
        if (!s.foreground.value) section.request = null;
      }
    });
  }

  void resume() {
    if (!ready || !s.foreground.value) return;
    for (final section in sections) {
      if (section.error == null) unawaited(load(section));
    }
  }

  void refreshDay() {
    if (schedule.value != null) unawaited(load(schedule));
  }

  // Settle all in-flight refusals first. Only discarded successful reads may
  // be fetched again, once, after this session has been confirmed.
  void recover() {
    if (!ready ||
        !visible ||
        !s.foreground.value ||
        s.reconfirmed.value !=
            (sessionEpoch: sessionEpoch, denialEpoch: s.denialEpoch) ||
        sections.any((section) => section.request != null)) {
      return;
    }
    for (final section in sections) {
      if (section.interrupted) {
        unawaited(s.http.recover(() => load(section, recovery: true)));
      }
    }
  }

  Future<void> load<T extends Object>(
    _Section<T> section, {
    bool recovery = false,
  }) async {
    if (!ready || !s.foreground.value || !context.allowed(section.route)) {
      return;
    }
    final epoch = s.denialEpoch;
    final request = section.fetch(school);
    setState(() {
      section.request = request;
      section.value = null;
      section.error = null;
      section.interrupted = false;
    });
    bool current() => ready && section.request == request && s.foreground.value;
    try {
      final value = await request;
      if (!current()) return;
      if (epoch == s.denialEpoch) section.value = value;
    } catch (e) {
      if (!current()) return;
      // The client rejects a successful response crossing a denial boundary.
      // Preserve real HTTP failures, including their original action headers.
      if (epoch == s.denialEpoch ||
          e is! StateError ||
          e.message != 'Access changed') {
        section.error = e;
      }
    }
    setState(() {
      section.request = null;
      section.interrupted =
          !recovery && section.value == null && section.error == null;
    });
    recover();
  }

  @override
  Widget build(BuildContext c) {
    // The router keys this state by school epoch. Never carry a group to
    // another school, even when the same eligibility fields are returned.
    final shown = <Object>{};
    Widget block<T extends Object>(
      _Section<T> section,
      Widget Function(T) render,
    ) {
      if (section.value case final value?) return render(value);
      if (section.error case final error?) {
        final condition = section.condition;
        if (condition != null && !shown.add(condition)) {
          return const SizedBox.shrink();
        }
        return ShErrorCard(error, () {
          if (!ready || section.error != error) return;
          for (final other in sections) {
            if (other == section ||
                condition != null && other.condition == condition) {
              unawaited(load(other));
            }
          }
        });
      }
      if (section.request != null) return const LinearProgressIndicator();
      return Run(c.tr('common.retry'), () => load(section));
    }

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
    final visits = campusVisits(s, school);
    final tiles = [
      for (final (name, icon) in const [
        ('recentCourses', Icons.history),
        ('compare', Icons.compare_arrows),
        ('groups', Icons.groups_outlined),
        ('wiki', Icons.menu_book_outlined),
      ])
        if (c.enabled(name))
          ShIconTile(
            switch (name) {
              'recentCourses' => c.tr('browse.recentlyViewed'),
              'compare' => c.tr('portal.campus.points.compare.title'),
              'groups' => c.tr('groups.viewAll'),
              _ => c.title(name),
            },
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
        await Future.wait([
          s.refreshUnread(),
          for (final section in sections) load(section),
        ]);
      },
      slivers: [
        if (!s.member)
          box(Tile(c.tr('home.title'), caption: c.tr('home.description'))),
        if (!ready) box(accessPrompt(c, 'auth')),
        if (!s.member)
          for (final entry in ['courses', 'teachers', 'me'])
            box(
              Tile(
                c.tr('home.entries.$entry.title'),
                caption: c.tr('home.entries.$entry.text'),
              ),
            ),
        if (ready && c.allowed('schedule'))
          box(
            block(
              schedule,
              (day) => _DayCard(day, () => unawaited(load(schedule))),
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
              builder: (_, count, _) => count == null || count == 0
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
            block(
              courses,
              (page) => _summary(c, 'catalog.recent', 'courses', [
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
            block(
              resources,
              (page) => _summary(c, 'resources.title', 'resources', [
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
            block(
              community,
              (page) => _summary(c, 'community.title', 'square', [
                for (final x in page.items.whereType<CommunityPostObject>())
                  ShCompactRow(
                    x.title,
                    caption: x.body,
                    onTap: () => openTarget(c, 'post', x.shortCode, school),
                  ),
              ]),
            ),
          ),
        if (ready && visits.isNotEmpty)
          box(
            _summary(c, 'browse.recentlyViewed', 'recentCourses', [
              for (final item in visits)
                ShCompactRow(
                  item.title,
                  caption: c.tr(
                    item.kind == 'course' ? 'nav.courses' : 'nav.teachers',
                  ),
                  onTap: () => openTarget(c, item.kind, item.code, item.school),
                ),
            ]),
          ),
        // The first row stays compact. Additional services and the directory
        // are still reachable without another school request on startup.
        if (tiles.length > 4)
          box(
            ShCard(
              Column(
                children: [
                  for (var i = 4; i < tiles.length; i += 4)
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        for (final tile in tiles.skip(i).take(4))
                          Expanded(child: tile),
                      ],
                    ),
                ],
              ),
              inset: 4,
            ),
          ),
        if (s.member)
          box(
            ShSectionHeader(
              c.tr(
                switch (DateTime.now().hour) {
                  < 6 => 'browse.lateNight',
                  < 12 => 'browse.goodMorning',
                  < 18 => 'browse.goodAfternoon',
                  _ => 'browse.goodEvening',
                },
                {
                  'name': s.user!.displayName.isEmpty
                      ? c.tr('browse.studentFallback')
                      : s.user!.displayName,
                },
              ),
            ),
          ),
        box(
          ShCard(
            Column(
              children: [
                if (s.member && c.allowed('campusDirectory'))
                  c.routeRow('campusDirectory', Icons.school_outlined),
                if (s.member && c.allowed('search'))
                  c.routeRow(
                    'search',
                    Icons.local_fire_department_outlined,
                    label: c.tr('browse.popular'),
                  ),
                if (s.member && c.allowed('favorites'))
                  c.routeRow(
                    'favorites',
                    Icons.bookmark_outline,
                    label: c.tr('browse.favorites'),
                  ),
                if (s.member && s.capabilities.contains('community'))
                  c.routeRow(
                    'square',
                    Icons.forum_outlined,
                    label: c.tr('community.title'),
                  ),
                c.routeRow('portal', Icons.apps_outlined),
              ],
            ),
            inset: 0,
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
      tz.getLocation(widget.day.timeZone),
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
