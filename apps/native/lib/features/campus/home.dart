import 'dart:async';

import 'package:intl/intl.dart' show DateFormat;

import '../../core/class_day.dart';
import '../../core/ui.dart';
import '../catalog/catalog.dart';
import '../community/posts.dart' show campusFeed, ShXhsNoteCard;
import '../resources/resources.dart' show ResourceCard;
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
      sort: s.capabilities.contains('reviews')
          ? ListSchoolCoursesSort.reviews
          : ListSchoolCoursesSort.recent,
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
  bool discover = false;
  int feedRevision = 0;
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
    if (!ready || !s.foreground.value || !visible) return;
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
        void retry() {
          if (!ready || section.error != error) return;
          for (final other in sections) {
            if (other == section ||
                condition != null && other.condition == condition) {
              unawaited(load(other));
            }
          }
        }

        if (_eligibility(error)) {
          for (final ext in c.extensions) {
            final banner = ext.eligibilityBannerBuilder?.call(c, error, retry);
            if (banner != null) return banner;
          }
          final actions = extensionErrorActions(c, error, retry);
          final identity = c.entries(MobileSlot.profileIdentity).firstOrNull;
          return ShEligibilityBanner(
            onVerify: () {
              if (actions.isNotEmpty) {
                unawaited(
                  showScopedSheet<void>(
                    c,
                    (sheet) => SafeArea(
                      child: SingleChildScrollView(
                        padding: const EdgeInsets.all(16),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [const ShSheetHandle(), ...actions],
                        ),
                      ),
                    ),
                  ),
                );
              } else if (identity != null) {
                c.visit(identity.route, identity.params);
              } else {
                retry();
              }
            },
            retry: actions.isEmpty && identity == null ? null : retry,
          );
        }
        return ShErrorCard(error, retry, inset: false);
      }
      if (section.request != null) return const ShCardSkeleton();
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
    final active = sections.where((x) => c.allowed(x.route)).toList();
    final restricted = {
      if (ready)
        for (final section in active)
          if (_eligibility(section.error)) section.route,
    };
    final gated = restricted.isNotEmpty && restricted.length == active.length;
    final visits = campusVisits(s, school);
    final services = c.homeServices;
    final today = schedule.value?.todayDate;
    final canDiscover = c.enabled('community');
    void switchMode(bool value) => setState(() => discover = value);
    final header = PinnedHeaderSliver(
      child: ShNav(
        ShTabBar(
          {
            'campus': c.tr('mobile.campus'),
            if (canDiscover) 'discover': c.tr('nav.discover'),
          },
          discover ? 'discover' : 'campus',
          (key) => switchMode(key == 'discover'),
          large: true,
        ),
        leading: const ShMenuButton(),
        actions: [
          if (c.enabled('search'))
            ShNavButton(
              const ShIcon(ShIconName.search, size: 19),
              c.tr('common.search'),
              () => c.visit('search'),
            ),
          if (c.enabled('notifications')) const ShBell(),
        ],
      ),
    );
    if (discover && canDiscover) {
      return ShPageScaffold(
        key: const ValueKey('discover'),
        root: 'campus',
        title: c.title('campus'),
        onRefresh: () async {
          setState(() => feedRevision++);
        },
        slivers: [
          header,
          if (ready && c.allowed('community'))
            KeyedSubtree(key: ValueKey(feedRevision), child: campusFeed())
          else
            box(accessPrompt(c, 'community')),
        ],
      );
    }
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
        header,
        if (s.member && !ready) box(accessPrompt(c, 'auth')),
        SliverPadding(
          padding: const EdgeInsets.symmetric(horizontal: 10),
          sliver: slivers([
            if (!s.member) ...[
              box(const SizedBox(height: 9)),
              box(_Welcome(canDiscover ? () => switchMode(true) : null)),
            ] else ...[
              box(
                Padding(
                  padding: const EdgeInsets.fromLTRB(2, 6, 2, 6),
                  child: Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    spacing: 8,
                    children: [
                      const Flexible(child: ShSchoolPill()),
                      Flexible(
                        child: Text(
                          DateFormat.MMMEd(Localizations.localeOf(c).toString())
                              .format(
                                today == null
                                    ? c.displayTime
                                    : DateTime.parse(today),
                              ),
                          textAlign: TextAlign.end,
                          style: TextStyle(
                            fontSize: 11.5,
                            color: c.tokens.label2,
                            fontFeatures: tabular,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              if (ready && c.allowed('schedule'))
                box(
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: block(
                      schedule,
                      (day) => _DayCard(day, () => unawaited(load(schedule))),
                    ),
                  ),
                ),
              if (gated)
                for (final other in [courses, resources, community])
                  if (c.allowed(other.route) &&
                      !shown.contains(other.condition))
                    box(
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: block(other, (_) => const SizedBox.shrink()),
                      ),
                    ),
            ],
            if (c.allowed('notifications'))
              box(
                ValueListenableBuilder(
                  valueListenable: s.unreadError,
                  builder: (_, error, _) => error == null
                      ? const SizedBox.shrink()
                      : ShCompactRow(
                          c.tr(error),
                          icon: ShIconName.bell,
                          trailing: Run(c.tr('common.retry'), s.refreshUnread),
                        ),
                ),
              ),
            box(ShQuickRail(services, onAll: () => _tools(c, services))),
            if (restricted.isNotEmpty || !s.member) box(_Preview(restricted)),
            if (ready && !gated && c.allowed('courses'))
              box(
                block(
                  courses,
                  (page) => _summary(
                    c,
                    c.allowed('reviews')
                        ? 'mobile.hotCourses'
                        : 'catalog.recent',
                    'courses',
                    [
                      for (final (index, x) in page.items.indexed)
                        CourseCard(
                          x,
                          page.facets.departments
                              .where((d) => d.id == x.departmentId)
                              .firstOrNull
                              ?.name,
                          () => openTarget(c, 'course', x.shortCode, school),
                          rank: c.allowed('reviews') ? index + 1 : null,
                          preview: true,
                        ),
                    ],
                  ),
                ),
              ),
            if (ready && !gated && c.allowed('resources'))
              box(
                block(
                  resources,
                  (page) => _summary(c, 'mobile.featured', 'resources', [
                    for (final x in page.items)
                      ResourceCard(
                        x,
                        () => openTarget(c, 'resource', x.shortCode, school),
                        preview: true,
                      ),
                  ]),
                ),
              ),
            if (ready && !gated && c.allowed('community'))
              box(
                block(
                  community,
                  (page) => _summary(c, 'mobile.discussions', 'square', [
                    for (final x
                        in page.items.whereType<CommunityPostObject>().take(2))
                      ShXhsNoteCard(
                        x,
                        mini: true,
                        open: () => openTarget(c, 'post', x.shortCode, school),
                      ),
                  ]),
                ),
              ),
            if (ready && !gated && visits.isNotEmpty)
              box(
                _summary(c, 'browse.recentlyViewed', 'recentCourses', [
                  for (final item in visits)
                    ShCompactRow(
                      item.title,
                      caption: c.tr(
                        item.kind == 'course' ? 'nav.courses' : 'nav.teachers',
                      ),
                      onTap: () =>
                          openTarget(c, item.kind, item.code, item.school),
                    ),
                ]),
              ),
          ]),
        ),
      ],
    );
  }

  bool _eligibility(Object? error) =>
      statusOf(error) == 403 &&
      problemMeta(error)?.eligibilityMissing.isNotEmpty == true;

  Future<void> _tools(BuildContext c, List<HomeService> items) async {
    final owner = (s.sessionEpoch, s.schoolEpoch, s.denialEpoch);
    final open = await showScopedSheet<VoidCallback>(c, (sheet) {
      Widget row(String title, ShIconName icon, VoidCallback action) =>
          ShCompactRow(
            title,
            icon: icon,
            onTap: () => Navigator.pop(sheet, action),
          );
      return SafeArea(
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const ShSheetHandle(),
              ShSectionGroup([
                for (final item in items) row(item.title, item.icon, item.open),
              ], header: c.tr('mobile.tools')),
              ShSectionGroup(
                [
                  if (!s.member && c.enabled('notifications'))
                    row(
                      c.title('notifications'),
                      ShIconName.inbox,
                      () => c.visit('notifications'),
                    ),
                  if (c.allowed('schedule'))
                    row(
                      c.title('schedule'),
                      ShIconName.calendarDays,
                      () => c.visit('schedule'),
                    ),
                  if (c.allowed('search'))
                    row(
                      c.tr('browse.popular'),
                      ShIconName.flame,
                      () => c.visit('search'),
                    ),
                  if (c.allowed('favorites'))
                    row(
                      c.tr('browse.favorites'),
                      ShIconName.bookmark,
                      () => c.visit('favorites'),
                    ),
                  if (s.member && s.capabilities.contains('community'))
                    row(
                      c.tr('community.title'),
                      ShIconName.messagesSquare,
                      () => c.visit('square'),
                    ),
                  row(
                    c.title('portal'),
                    ShIconName.layoutGrid,
                    () => c.visit('portal'),
                  ),
                ],
                header: c.tr('nav.campus'),
                band: false,
              ),
            ],
          ),
        ),
      );
    });
    if (mounted && owner == (s.sessionEpoch, s.schoolEpoch, s.denialEpoch)) {
      open?.call();
    }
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
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 3),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      c.tr(title),
                      style: const TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                  ConstrainedBox(
                    constraints: BoxConstraints(
                      maxWidth: MediaQuery.sizeOf(c).width * .4,
                    ),
                    child: TextButton.icon(
                      style: TextButton.styleFrom(
                        minimumSize: const Size.square(44),
                        padding: EdgeInsets.zero,
                        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                      ),
                      onPressed: () => route == 'square'
                          ? setState(() => discover = true)
                          : c.visit(route),
                      iconAlignment: IconAlignment.end,
                      label: Text(
                        c.tr(switch (route) {
                          'courses' => 'mobile.allCourses',
                          'resources' => 'mobile.library',
                          'square' => 'mobile.explore',
                          _ => 'common.all',
                        }),
                        style: const TextStyle(fontSize: 11.5),
                      ),
                      icon: const ShIcon(ShIconName.chevronRight, size: 13),
                    ),
                  ),
                ],
              ),
            ),
            if (route == 'square')
              ShMasonryGrid([
                for (final row in rows) (height: 128.0, child: row),
              ], mini: true)
            else
              ShSectionGroup(
                rows,
                indent: route == 'resources' ? 55 : 12,
                band: false,
              ),
          ],
        );
}

class _Welcome extends StatelessWidget {
  const _Welcome(this.explore);
  final VoidCallback? explore;
  @override
  Widget build(BuildContext c) => Container(
    decoration: BoxDecoration(
      gradient: ShGradients.hero,
      borderRadius: BorderRadius.circular(14),
      boxShadow: c.tokens.shadowCard,
    ),
    padding: const EdgeInsets.all(14),
    margin: const EdgeInsets.only(bottom: 8),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          spacing: 6,
          children: [
            Container(
              decoration: BoxDecoration(
                color: Colors.white24,
                borderRadius: BorderRadius.circular(7),
              ),
              padding: const EdgeInsets.all(5),
              child: const ShIcon(
                ShIconName.bookOpen,
                filled: true,
                size: 15,
                color: Colors.white,
              ),
            ),
            Expanded(
              child: Text(
                c.tr('brand.name'),
                style: const TextStyle(
                  color: Colors.white,
                  fontWeight: FontWeight.w500,
                ),
              ),
            ),
            ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: MediaQuery.sizeOf(c).width * .42,
              ),
              child: const ShSchoolPill(glass: true),
            ),
          ],
        ),
        const SizedBox(height: 10),
        Text(
          c.tr('mobile.welcome'),
          style: const TextStyle(
            color: Colors.white,
            fontWeight: FontWeight.w600,
            fontSize: 20,
            height: 1.3,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          c.tr('mobile.intro'),
          style: const TextStyle(color: Color(0xccffffff), fontSize: 12),
        ),
        const SizedBox(height: 12),
        Wrap(
          spacing: 8,
          runSpacing: 6,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            FilledButton.icon(
              key: const ValueKey('sign-in'),
              onPressed: () => c.visit('auth'),
              icon: const ShIcon(ShIconName.shieldCheck, size: 14),
              label: Text(c.tr('mobile.signIn')),
              style: FilledButton.styleFrom(
                shape: const StadiumBorder(),
                foregroundColor: c.tokens.surfaceHero,
                backgroundColor: Colors.white,
                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                minimumSize: const Size.square(44),
                padding: const EdgeInsets.symmetric(horizontal: 13),
                textStyle: Theme.of(c).textTheme.bodyMedium
                    ?.copyWith(fontSize: 12.5, fontWeight: FontWeight.w500),
              ),
            ),
            if (explore != null)
              TextButton.icon(
                iconAlignment: IconAlignment.end,
                onPressed: explore,
                style: TextButton.styleFrom(
                  backgroundColor: Colors.white12,
                  foregroundColor: Colors.white,
                  minimumSize: const Size.square(44),
                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  padding: const EdgeInsets.symmetric(horizontal: 11),
                ),
                icon: const ShIcon(ShIconName.chevronRight, size: 13),
                label: Text(
                  c.tr('mobile.explore'),
                  style: const TextStyle(fontSize: 12),
                ),
              ),
          ],
        ),
      ],
    ),
  );
}

class _Preview extends StatelessWidget {
  const _Preview(this.restricted);
  final Set<String> restricted;
  bool get locked => restricted.isNotEmpty;
  @override
  Widget build(BuildContext c) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(3, 10, 3, 6),
        child: Text(
          c.tr(locked ? 'mobile.capabilities' : 'mobile.guestServices'),
          style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w500),
        ),
      ),
      ShSectionGroup([
        for (final (key, icon, tone, route) in [
          if (locked)
            ('schedule', ShIconName.calendarDays, ShTile.blue, 'schedule'),
          (
            'courses',
            locked ? ShIconName.star : ShIconName.bookOpen,
            locked ? ShTile.orange : ShTile.blue,
            'courses',
          ),
          (
            'resources',
            ShIconName.fileText,
            locked ? ShTile.green : ShTile.orange,
            'resources',
          ),
          (
            'square',
            ShIconName.messagesSquare,
            locked ? ShTile.purple : ShTile.green,
            'community',
          ),
        ])
          if (c.enabled(route))
            ShCompactRow(
              c.tr('mobile.$key'),
              icon: locked ? null : icon,
              tileTone: tone,
              caption: c.tr('mobile.${key}Hint'),
              onTap: () => c.visit(route),
              trailing: restricted.contains(route)
                  ? ConstrainedBox(
                      constraints: BoxConstraints(
                        maxWidth: MediaQuery.sizeOf(c).width * .22,
                      ),
                      child: ShMicroTag(
                        c.tr('mobile.locked'),
                        tone: ShTone.neutral,
                      ),
                    )
                  : null,
            ),
      ]),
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
  Timer? timer;
  @override
  void initState() {
    super.initState();
    timer = Timer.periodic(const Duration(minutes: 1), (_) {
      if (mounted &&
          TickerMode.valuesOf(context).enabled &&
          context.session.foreground.value) {
        final day = widget.day;
        final now = classLocalTime(context.displayTime, day.timeZone);
        if (day.todayDate != null &&
            DateFormat('yyyy-MM-dd', 'en').format(now) != day.todayDate) {
          widget.reload();
        } else {
          setState(() {});
        }
      }
    });
  }

  @override
  void dispose() {
    timer?.cancel();
    super.dispose();
  }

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
      gap: 0,
      inset: 10,
      Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Wrap(
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Wrap(
                spacing: 8,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Text(
                    c.tr('mobile.today'),
                    style: const TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.all(2),
                    decoration: BoxDecoration(
                      color: c.tokens.fill,
                      borderRadius: BorderRadius.circular(30),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        for (final key in ['today', 'tomorrow']) ...[
                          Semantics(
                            selected: selected == key,
                            child: TextButton(
                              style: TextButton.styleFrom(
                                minimumSize: const Size.square(44),
                                backgroundColor: selected == key
                                    ? c.surface
                                    : null,
                                padding: const EdgeInsets.symmetric(
                                  horizontal: 9,
                                ),
                                foregroundColor: selected == key
                                    ? c.tokens.label
                                    : c.tokens.label2,
                                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                              ),
                              onPressed: () => setState(() => selected = key),
                              child: Text(
                                c.tr('home.$key'),
                                style: TextStyle(
                                  fontSize: 11.5,
                                  fontWeight: selected == key
                                      ? FontWeight.w500
                                      : FontWeight.w400,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
              TextButton.icon(
                onPressed: () => c.visit('schedule'),
                iconAlignment: IconAlignment.end,
                style: TextButton.styleFrom(
                  foregroundColor: c.accent,
                  minimumSize: const Size.square(44),
                  padding: EdgeInsets.zero,
                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                ),
                icon: const ShIcon(ShIconName.chevronRight, size: 14),
                label: Text(
                  c.tr('home.weekSchedule'),
                  style: const TextStyle(fontSize: 11.5),
                ),
              ),
            ],
          ),
          if (!today && current != null)
            Text(
              DateFormat.MMMEd(locale).format(DateTime.parse(current)),
              style: TextStyle(color: c.secondary),
            ),
          if (day.state == NextClassDayState.unavailable)
            ShEmptyState(
              c.tr('schedule.nextUnavailable'),
              icon: ShIconName.calendarDays,
              action: TextButton(
                onPressed: widget.reload,
                child: Text(c.tr('common.retry')),
              ),
            )
          else ...[
            if (items.isEmpty)
              ShEmptyState(
                c.tr('home.noClasses'),
                icon: ShIconName.calendarDays,
              ),
            for (final (i, lesson) in items.indexed) ...[_lesson(c, lesson, i)],
            if (showNext) ...[
              ShSectionHeader(
                c.tr('home.nextDay', {
                  'date': DateFormat.MMMEd(locale).format(DateTime.parse(next)),
                }),
              ),
              for (final (i, lesson) in day.items.indexed)
                _lesson(c, lesson, i),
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

  Widget _lesson(BuildContext c, NextLesson item, int index) {
    final now = c.displayTime;
    final live = !now.isBefore(item.startsAt) && now.isBefore(item.endsAt);
    final done = !now.isBefore(item.endsAt);
    final clock = DateFormat.Hm(Localizations.localeOf(c).toString());
    String time(DateTime instant) =>
        clock.format(classLocalTime(instant, widget.day.timeZone));
    final tone = c.tokens.coursePalette[index % 8];
    final periods = c.tr('schedule.periodsRange', {
      'start': item.startPeriod,
      'end': item.endPeriod,
    });
    final status = live
        ? c.tr('home.inClass')
        : done
        ? c.tr('home.finished')
        : time(item.endsAt);
    return Padding(
      padding: const EdgeInsets.only(top: 5),
      child: Opacity(
        opacity: done ? .68 : 1,
        child: Material(
          color: tone.soft,
          clipBehavior: Clip.antiAlias,
          borderRadius: BorderRadius.circular(8),
          child: InkWell(
            onTap: () => openTarget(
              c,
              'course',
              item.courseShortCode,
              c.session.http.school,
            ),
            child: Container(
              decoration: BoxDecoration(
                border: BorderDirectional(
                  start: BorderSide(color: tone.fg, width: 3),
                ),
              ),
              padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 8),
              child: IntrinsicHeight(
                child: Row(
                  spacing: 9,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    SizedBox(
                      width: MediaQuery.textScalerOf(c).scale(46),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Text(
                            time(item.startsAt),
                            semanticsLabel:
                                '${time(item.startsAt)} – ${time(item.endsAt)}',
                            textDirection: TextDirection.ltr,
                            style: TextStyle(
                              fontFeatures: tabular,
                              fontWeight: FontWeight.w500,
                              fontSize: 13.5,
                              color: live ? c.accent : c.tokens.label,
                            ),
                          ),
                          Text(
                            periods,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontFeatures: tabular,
                              fontSize: 10.5,
                              height: 1.16,
                              color: c.secondary,
                            ),
                          ),
                        ],
                      ),
                    ),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisAlignment: MainAxisAlignment.center,
                        spacing: 3,
                        children: [
                          Text(
                            item.courseName,
                            maxLines:
                                MediaQuery.textScalerOf(c).scale(10) >= 13.5
                                ? 2
                                : 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              fontWeight: FontWeight.w500,
                              fontSize: 13.5,
                              height: 1.35,
                            ),
                          ),
                          DefaultTextStyle(
                            style: Theme.of(c).textTheme.bodySmall!.copyWith(
                              fontSize: 11.5,
                              height: 1.2,
                              color: c.tokens.label2,
                            ),
                            child: Wrap(
                              children: [
                                if (item.location.isNotEmpty)
                                  Text(item.location),
                                if (item.teachers.isNotEmpty)
                                  Text(
                                    "${item.location.isEmpty ? '' : ' · '}${item.teachers.map((t) => t.name).join(' · ')}",
                                  ),
                              ],
                            ),
                          ),
                          if (MediaQuery.sizeOf(c).width < 360 ||
                              MediaQuery.textScalerOf(c).scale(10) >= 13.5)
                            ShMicroTag(
                              status,
                              tone: live ? ShTone.success : ShTone.neutral,
                              dot: live,
                            ),
                        ],
                      ),
                    ),
                    if (MediaQuery.sizeOf(c).width >= 360 &&
                        MediaQuery.textScalerOf(c).scale(10) < 13.5)
                      Align(
                        alignment: AlignmentDirectional.topEnd,
                        child: ConstrainedBox(
                          constraints: BoxConstraints(
                            maxWidth: MediaQuery.sizeOf(c).width * .25,
                          ),
                          child: ShMicroTag(
                            status,
                            tone: live ? ShTone.success : ShTone.neutral,
                            dot: live,
                          ),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
