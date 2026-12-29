import 'dart:ui' show ImageFilter;

import '../features/account/account.dart';
import '../features/account/grants.dart';
import '../features/account/me.dart';
import '../features/auth/login.dart';
import '../features/campus/directory.dart';
import '../features/campus/home.dart';
import '../features/campus/portal.dart';
import '../features/catalog/catalog.dart';
import '../features/catalog/compare.dart';
import '../features/catalog/study.dart';
import '../features/community/posts.dart';
import '../features/community/square.dart';
import '../features/favorites/favorites.dart';
import '../features/feedback/tickets.dart';
import '../features/groups/groups.dart';
import '../features/legal/reading.dart';
import '../features/moderation/triage.dart';
import '../features/moderation/rules.dart' show queueGrant;
import '../features/notifications/inbox.dart';
import '../features/resources/resources.dart';
import '../features/reviews/editor.dart';
import '../features/reviews/reviews.dart';
import '../features/schedule/schedule.dart';
import '../features/wiki/wiki.dart';
import 'ui.dart';

enum RouteSchoolSource { account, current, resource }

class AppRouteMeta {
  const AppRouteMeta({
    required this.titleKey,
    required this.view,
    this.titleKeysByKind = const {},
    this.sensitive = false,
    this.sliver = false,
    this.fullBleed = false,
    this.creates = false,
    this.member = true,
    this.consentExempt = false,
    this.permission,
    this.globalScope = false,
    this.capability,
    this.school = false,
    RouteSchoolSource? schoolSource,
    this.currentWhenUntargeted = false,
    this.protectedContent = false,
  }) : schoolSource =
           schoolSource ??
           (school ? RouteSchoolSource.current : RouteSchoolSource.account);
  final String titleKey;
  final Map<String, String> titleKeysByKind;
  final WidgetBuilder view;
  // Rows and section bands fill the viewport. Standalone controls supply their own inset.
  final bool fullBleed;
  final bool sensitive,
      sliver,
      creates,
      member,
      globalScope,
      school,
      consentExempt;
  final String? permission, capability;
  final RouteSchoolSource schoolSource;
  final bool protectedContent, currentWhenUntargeted;
  bool get schoolScoped => schoolSource != RouteSchoolSource.account;

  // A new composition uses the active directory. An existing object, draft
  // or explicit destination must keep its own authoritative school.
  RouteSchoolSource sourceFor(Map<String, String> params) {
    if (currentWhenUntargeted &&
        !params.keys.any(
          const {
            'school',
            'id',
            'code',
            'draft',
            'reviewId',
            'course',
            'linked_id',
          }.contains,
        )) {
      return RouteSchoolSource.current;
    }
    return schoolSource;
  }

  Map<String, String> queryFor(
    SessionController s,
    Map<String, String> params,
  ) {
    final target = switch (sourceFor(params)) {
      RouteSchoolSource.account => '',
      RouteSchoolSource.current => s.http.school,
      RouteSchoolSource.resource => params['school'] ?? '',
    };
    return {
      for (final item in params.entries)
        if (item.key != 'school') item.key: item.value,
      if (target.isNotEmpty) 'school': target,
    };
  }

  bool enabled(SessionController s) =>
      (!creates || !s.closing) &&
      (capability == null || s.capabilities.contains(capability));
  bool needsSchool(SessionController s, String? requested) =>
      school && (requested ?? '').isEmpty && s.http.school.isEmpty;

  bool allows(SessionController s) {
    final p = s.user;
    if (member && p == null || !enabled(s)) {
      return false;
    }
    return permits(p, permission, globalScope: globalScope);
  }

  static bool permits(
    Principal? p,
    String? permission, {
    required bool globalScope,
  }) {
    if (permission == null || p?.isSuperAdmin == true) return true;
    return p?.grants.any(
          (g) =>
              g.permission == permission &&
              (g.groupId == '*' || (!globalScope && queueGrant(g))) &&
              (!globalScope ||
                  g.school == '*' && g.campus == '*' && g.module == '*'),
        ) ??
        false;
  }
}

final routes = <String, AppRouteMeta>{
  'auth': AppRouteMeta(
    fullBleed: true,
    sensitive: true,
    titleKey: 'auth.login',
    member: false,
    view: (c) => ListenableBuilder(
      listenable: c.session.navigation,
      builder: (_, _) => LoginScreen(key: ValueKey(c.session.capabilities)),
    ),
  ),
  'consent': const AppRouteMeta(
    fullBleed: true,
    consentExempt: true,
    sensitive: true,
    titleKey: 'consent.title',
    view: consent,
  ),
  'legalReading': AppRouteMeta(
    consentExempt: true,
    sensitive: true,
    capability: 'legal',
    titleKey: 'legal.title',
    member: false,
    view: (c) => LegalReading(
      slug: c.param('slug'),
      readOnly: c.session.user == null,
      key: ValueKey((c.param('slug'), c.session.http.locale)),
    ),
  ),
  'campus': const AppRouteMeta(titleKey: 'nav.home', member: false, view: home),
  'study': const AppRouteMeta(
    titleKey: 'nav.study',
    member: false,
    view: study,
  ),
  'square': const AppRouteMeta(
    titleKey: 'community.square',
    member: false,
    view: square,
  ),
  'me': const AppRouteMeta(titleKey: 'nav.me', member: false, view: me),
  'portal': const AppRouteMeta(
    titleKey: 'nav.products',
    member: false,
    view: portal,
  ),
  'campusDirectory': const AppRouteMeta(
    titleKey: 'nav.campusSections',
    sliver: true,
    school: true,
    capability: 'catalog',
    view: campusDirectory,
  ),
  'publicProfile': const AppRouteMeta(
    titleKey: 'profile.public',
    member: false,
    view: publicProfile,
  ),
  'oauthAuthorize': const AppRouteMeta(
    titleKey: 'openPlatform.authorize.title',
    capability: 'open_platform',
    sensitive: true,
    view: oauthAuthorize,
  ),
  'developerApps': const AppRouteMeta(
    sensitive: true,
    titleKey: 'openPlatform.developers.title',
    capability: 'open_platform',
    sliver: true,
    view: developerApps,
  ),
  'search': const AppRouteMeta(
    schoolSource: RouteSchoolSource.current,
    sliver: true,
    titleKey: 'search.title',
    view: search,
    capability: 'search',
  ),
  'courses': AppRouteMeta(
    sliver: true,
    titleKey: 'nav.courses',
    school: true,
    capability: 'catalog',
    view: (c) => catalog(c),
  ),
  'teachers': AppRouteMeta(
    sliver: true,
    titleKey: 'nav.teachers',
    school: true,
    capability: 'catalog',
    view: (c) => catalog(c, teachers: true),
  ),
  'schedule': const AppRouteMeta(
    titleKey: 'schedule.title',
    school: true,
    capability: 'catalog',
    view: schedule,
  ),
  'subject': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    protectedContent: true,
    sliver: true,
    titleKey: 'academic.subject.facts',
    titleKeysByKind: {
      'course': 'academic.subject.courseTitle',
      'teacher': 'academic.subject.teacherTitle',
    },
    capability: 'catalog',
    view: subject,
  ),
  'teacherHomepage': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    titleKey: 'teacherHomepage.title',
    capability: 'catalog',
    view: teacherHomepage,
  ),
  'reviews': AppRouteMeta(
    sliver: true,
    titleKey: 'browse.reviews',
    school: true,
    capability: 'reviews',
    view: (c) => reviewList(c, school: c.school),
  ),
  'review': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    protectedContent: true,
    sliver: true,
    titleKey: 'browse.reviews',
    capability: 'reviews',
    view: review,
  ),
  'drafts': const AppRouteMeta(
    sliver: true,
    titleKey: 'me.reviews',
    capability: 'reviews',
    view: drafts,
  ),
  'editor': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    creates: true,
    titleKey: 'compose.review',
    school: true,
    capability: 'reviews',
    sliver: true,
    view: editorScreen,
  ),
  'wiki': const AppRouteMeta(
    sliver: true,
    protectedContent: true,
    titleKey: 'wiki.title',
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    school: true,
    capability: 'wiki',
    view: wiki,
  ),
  'wikiEditor': const AppRouteMeta(
    sliver: true,
    protectedContent: true,
    titleKey: 'wiki.edit',
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    school: true,
    capability: 'wiki',
    view: wikiEditor,
  ),
  'wikiWorkspace': const AppRouteMeta(
    sliver: true,
    protectedContent: true,
    titleKey: 'wiki.mine',
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    school: true,
    capability: 'wiki',
    view: wikiWorkspace,
  ),
  'wikiHistory': const AppRouteMeta(
    sliver: true,
    protectedContent: true,
    titleKey: 'wiki.history',
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    school: true,
    capability: 'wiki',
    view: wikiHistory,
  ),
  'wikiPage': const AppRouteMeta(
    sliver: true,
    protectedContent: true,
    titleKey: 'search.kinds.wiki',
    schoolSource: RouteSchoolSource.resource,
    sensitive: true,
    school: true,
    capability: 'wiki',
    view: wikiPage,
  ),
  'resources': const AppRouteMeta(
    sensitive: true,
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sliver: true,
    titleKey: 'resources.title',
    school: true,
    capability: 'resources',
    view: resources,
  ),
  'resource': AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    protectedContent: true,
    titleKey: 'search.kinds.resource',
    capability: 'resources',
    view: (_) => const ResourceScreen(),
  ),
  'upload': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    creates: true,
    titleKey: 'resources.new',
    capability: 'resources',
    school: true,
    view: upload,
  ),
  'community': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sliver: true,
    titleKey: 'community.title',
    capability: 'community',
    school: true,
    view: feed,
  ),
  'post': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    sliver: true,
    titleKey: 'search.kinds.post',
    capability: 'community',
    view: post,
  ),
  'publish': const AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sensitive: true,
    creates: true,
    titleKey: 'community.new',
    capability: 'community',
    school: true,
    view: publish,
  ),
  'groups': const AppRouteMeta(
    fullBleed: true,
    sliver: true,
    titleKey: 'groups.title',
    capability: 'groups',
    school: true,
    view: groups,
  ),
  'group': const AppRouteMeta(
    protectedContent: true,
    schoolSource: RouteSchoolSource.resource,
    sliver: true,
    titleKey: 'groups.title',
    capability: 'groups',
    view: group,
  ),
  'grants': const AppRouteMeta(
    sensitive: true,
    titleKey: 'openPlatform.authorizedApps.title',
    capability: 'open_platform',
    view: grants,
  ),
  'recentCourses': const AppRouteMeta(
    titleKey: 'compare.recentCourses',
    capability: 'catalog',
    view: recentCourses,
  ),
  'compare': AppRouteMeta(
    schoolSource: RouteSchoolSource.resource,
    currentWhenUntargeted: true,
    sliver: true,
    titleKey: 'compare.title',
    school: true,
    capability: 'reviews',
    view: (_) => const CourseCompare(),
  ),
  'reviewVotes': const AppRouteMeta(
    fullBleed: true,
    sliver: true,
    titleKey: 'me.reviewVotes',
    capability: 'reviews',
    view: reviewVotes,
  ),
  'myReview': const AppRouteMeta(
    fullBleed: true,
    schoolSource: RouteSchoolSource.resource,
    titleKey: 'me.reviews',
    capability: 'reviews',
    view: myReview,
  ),
  'feedback': const AppRouteMeta(
    sensitive: true,
    sliver: true,
    titleKey: 'feedback.title',
    capability: 'feedback',
    view: feedbackTickets,
  ),
  'feedbackDetail': const AppRouteMeta(
    sensitive: true,
    sliver: true,
    titleKey: 'feedback.detailTitle',
    capability: 'feedback',
    view: feedbackDetail,
  ),
  'favorites': const AppRouteMeta(
    fullBleed: true,
    sensitive: true,
    sliver: true,
    titleKey: 'favorites.title',
    capability: 'favorites',
    view: favorites,
  ),
  'notifications': const AppRouteMeta(
    fullBleed: true,
    sliver: true,
    sensitive: true,
    titleKey: 'notifications.title',
    capability: 'notifications',
    view: inbox,
  ),
  'triage': AppRouteMeta(
    schoolSource: RouteSchoolSource.current,
    sensitive: true,
    titleKey: 'me.workbench',
    capability: 'moderation',
    permission: 'moderation.decide',
    view: (_) => const ModerationTriageScreen(),
  ),
  'profile': const AppRouteMeta(
    sensitive: true,
    titleKey: 'profile.title',
    view: profile,
  ),
  'devices': const AppRouteMeta(
    sensitive: true,
    titleKey: 'devices.title',
    view: devices,
  ),
  'settings': const AppRouteMeta(
    fullBleed: true,
    titleKey: 'nav.settings',
    member: false,
    view: settings,
  ),
};

const roots = ['campus', 'study', 'square', 'me'];

Map<String, AppRouteMeta> registerRoutes(
  List<StuHelperNativeExtension> extensions,
) {
  final all = {...routes};
  final contributions = <(MobileSlot, String)>{};
  for (final ext in extensions) {
    for (final e in ext.routes.entries) {
      if (all.containsKey(e.key) ||
          !RegExp(r'^[a-zA-Z][a-zA-Z0-9_-]*$').hasMatch(e.key)) {
        throw StateError('Invalid or duplicate route ${e.key}');
      }
      all[e.key] = e.value;
    }
  }
  for (final ext in extensions) {
    for (final item in ext.entries) {
      if (!all.containsKey(item.route) ||
          !contributions.add((item.slot, item.route))) {
        throw StateError(
          'Invalid contribution ${item.slot.value}/${item.route}',
        );
      }
      if (item.params.containsKey('school') ||
          item.params.values.any(
            (v) => !RegExp(r'^[a-zA-Z0-9_-]{1,80}$').hasMatch(v),
          )) {
        throw StateError('Invalid slot parameters');
      }
    }
  }
  return all;
}

String routePath(BuildContext c, String name) => '/$name';

class NativeRouter {
  NativeRouter(this.s, List<StuHelperNativeExtension> extensions)
    : all = registerRoutes(extensions) {
    s.schoolChanges.addListener(switchSchool);
    s.navigation.addListener(reconcile);
  }
  final SessionController s;
  final Map<String, AppRouteMeta> all;
  final rootNavigatorKey = GlobalKey<NavigatorState>();
  final shellKey = GlobalKey<StatefulNavigationShellState>();
  final branchKeys = [for (final _ in roots) GlobalKey<NavigatorState>()];
  final _schoolRequests = ValueNotifier(0);
  late final config = ValueNotifier(configuration());
  late final router = GoRouter.routingConfig(
    navigatorKey: rootNavigatorKey,
    routingConfig: config,
    initialLocation: '/campus',
    overridePlatformDefaultLocation: true,
  );

  void dispose() {
    s.schoolChanges.removeListener(switchSchool);
    s.navigation.removeListener(reconcile);
    router.dispose();
    config.dispose();
    _schoolRequests.dispose();
  }

  void reconcile() {
    final uri = router.state.uri;
    final name = uri.pathSegments.lastOrNull;
    final meta = all[name];
    if (s.user?.consentRequired == true && meta?.consentExempt != true ||
        s.member &&
            (name == 'auth' ||
                name == 'consent' &&
                    uri.queryParameters['tab'] != 'agreements' ||
                name == 'campus' && s.pendingIntent != null) ||
        s.user != null && meta != null && !meta.allows(s)) {
      router.go(uri.toString());
    }
  }

  void switchSchool() {
    final stack = router.routerDelegate.currentConfiguration;
    final base = stack.uri.pathSegments;
    // Only root navigator pushes can be school-scoped. Preserve account
    // pages and their imperative completion futures when switching schools.
    final scoped = all[base.lastOrNull]?.schoolScoped == true;
    final root = roots.contains(base.firstOrNull) ? base.first : 'campus';
    var next = router.configuration.findMatch(
      scoped ? Uri(path: '/$root') : stack.uri,
      extra: scoped ? null : stack.extra,
    );
    Iterable<ImperativeRouteMatch> pushes(List<RouteMatchBase> matches) sync* {
      for (final match in matches) {
        if (match is ShellRouteMatch) yield* pushes(match.matches);
        if (match is ImperativeRouteMatch) yield match;
      }
    }

    var removed = scoped;
    for (final push in pushes(stack.matches)) {
      if (all[push.matches.uri.pathSegments.lastOrNull]?.schoolScoped == true) {
        removed = true;
        if (!push.completer.isCompleted) push.complete();
      } else {
        next = next.push(push);
      }
    }
    if (removed) router.restore(next);
  }

  String? redirect(BuildContext c, GoRouterState state) {
    final segments = state.uri.pathSegments;
    if (segments.length == 2 &&
        roots.contains(segments.first) &&
        all.containsKey(segments.last)) {
      return _location('/${segments.last}', state.uri.queryParameters);
    }
    final name = segments.lastOrNull;
    final meta = all[name];
    if (meta == null) return '/campus';
    final params = state.uri.queryParameters;
    if (!meta.schoolScoped && params.containsKey('school')) {
      return _location(state.uri.path, meta.queryFor(s, params));
    }
    if (!meta.enabled(s)) return null;
    if (s.user == null && meta.member) {
      if (name != 'consent' && name != 'triage') {
        s.remember(name!, params, scoped: meta.schoolScoped);
      }
      return '/auth';
    }
    if (s.user?.consentRequired == true) {
      if (meta.consentExempt) return null;
      if (name != 'auth' &&
          name != 'campus' &&
          name != 'triage' &&
          s.pendingIntent == null) {
        s.remember(name!, params, scoped: meta.schoolScoped);
      }
      return '/consent';
    }
    if (s.member &&
        (name == 'auth' ||
            name == 'consent' && params['tab'] != 'agreements' ||
            name == 'campus' && s.pendingIntent != null)) {
      final intent = s.pendingIntent;
      if (intent == null) return '/campus';
      final target = all[intent.route]!;
      if (!target.allows(s)) {
        s.cancelIntent();
        return '/campus';
      }
      if (target.schoolScoped && s.loadingSchools) {
        return name == 'campus' ? null : '/campus';
      }
      final query = target.queryFor(s, {
        ...intent.params,
        if (intent.school.isNotEmpty) 'school': intent.school,
      });
      if (target.school && query['school'] == null) {
        if (target.sourceFor(intent.params) == RouteSchoolSource.resource) {
          s.cancelIntent();
        }
        return name == 'campus' ? null : '/campus';
      }
      return _location('/${intent.route}', query);
    }
    final query = meta.queryFor(s, params);
    if (meta.school && query['school'] == null) {
      if (meta.sourceFor(params) == RouteSchoolSource.resource) {
        s.cancelIntent();
        return '/campus';
      }
      s.remember(name!, params, scoped: true);
      // Redirecting to the current /campus URI does not rebuild its page.
      _schoolRequests.value++;
      return '/campus';
    }
    if (query['school'] != params['school']) {
      return _location(state.uri.path, query);
    }
    return null;
  }

  String _location(String path, Map<String, String> query) =>
      Uri(path: path, queryParameters: query.isEmpty ? null : query).toString();

  RoutingConfig configuration() {
    GoRoute page(String name) {
      final meta = all[name]!;
      return GoRoute(
        path: '/$name',
        parentNavigatorKey: rootNavigatorKey,
        onExit: name == 'auth'
            ? (_, _) {
                if (s.user == null) s.cancelIntent();
                return true;
              }
            : null,
        builder: (c, state) {
          final kind = state.uri.queryParameters['kind'];
          final title = c.tr(meta.titleKeysByKind[kind] ?? meta.titleKey);
          if (!meta.allows(s)) {
            return ShPageScaffold(
              title: title,
              slivers: [
                box(
                  ShEmptyState(
                    c.tr(
                      meta.enabled(s) ? 'error.forbidden' : 'notFound.disabled',
                    ),
                    action: TextButton(
                      onPressed: () => c.go('/campus'),
                      child: Text(c.tr('common.goHome')),
                    ),
                  ),
                ),
              ],
            );
          }
          s.consumeIntent(name);
          final content = NativeRouteBody(
            key: ValueKey(state.uri),
            schoolScoped: meta.schoolScoped,
            sensitive: meta.sensitive && meta.member,
            protectedContent: meta.protectedContent,
            sliver: meta.sliver,
            builder: meta.view,
          );
          if (name == 'triage') return content;
          if (name == 'legalReading') {
            return Scaffold(
              appBar: AppBar(title: Text(title)),
              body: SafeArea(child: content),
            );
          }
          return ShPageScaffold(
            key: ValueKey(state.uri),
            title: name == 'auth' ? '' : title,
            fullBleed: meta.fullBleed,
            leading: !c.canPop() && name != 'consent'
                ? IconButton(
                    tooltip: c.tr('common.goHome'),
                    icon: const ShIcon(ShIconName.house),
                    onPressed: () => c.go('/campus'),
                  )
                : null,
            actions: [
              if (name == 'notifications')
                ShNavButton(
                  const ShIcon(ShIconName.settings, size: 18),
                  c.tr('notifications.preferences.title'),
                  () => showPreferences(c),
                ),
            ],
            slivers: [meta.sliver ? content : box(content)],
          );
        },
      );
    }

    return RoutingConfig(
      redirect: redirect,
      routes: [
        StatefulShellRoute.indexedStack(
          key: shellKey,
          builder: (c, state, shell) => _Dock(shell),
          branches: [
            for (final (index, name) in roots.indexed)
              StatefulShellBranch(
                navigatorKey: branchKeys[index],
                routes: [
                  GoRoute(
                    path: '/$name',
                    builder: (c, state) => ListenableBuilder(
                      listenable: name == 'campus'
                          ? Listenable.merge([s.navigation, _schoolRequests])
                          : s.navigation,
                      builder: (context, _) => KeyedSubtree(
                        key: ValueKey((
                          name,
                          s.capabilities,
                          s.user?.id,
                          name == 'me' ? 0 : s.schoolEpoch,
                        )),
                        child: all[name]!.view(context),
                      ),
                    ),
                  ),
                ],
              ),
          ],
        ),
        for (final name in all.keys)
          if (!roots.contains(name)) page(name),
      ],
    );
  }
}

typedef _Action = ({
  String route,
  String label,
  ShIconName icon,
  String? subtitle,
  Map<String, String> params,
});

List<_Action> _actions(BuildContext c) {
  if (c.session.closing) return [];
  return [
    for (final (route, key, icon) in const [
      ('publish', 'compose.post', ShIconName.feather),
      ('editor', 'compose.review', ShIconName.penLine),
      ('upload', 'compose.resource', ShIconName.cloudUpload),
      ('wikiEditor', 'wiki.edit', ShIconName.bookOpen),
    ])
      if (c.enabled(route))
        (
          route: route,
          label: c.tr(key),
          subtitle: c.tr('mobile.compose.$route'),
          icon: icon,
          params: const <String, String>{},
        ),
    for (final e in c.entries(MobileSlot.composeActions))
      (
        route: e.route,
        label: c.slotTitle(e),
        subtitle: e.subtitleKey == null ? null : c.tr(e.subtitleKey!),
        icon: e.icon.glyph,
        params: e.params,
      ),
  ];
}

Future<void> compose(BuildContext c) async {
  final s = c.session;
  final actions = _actions(c);
  final owner = (s.sessionEpoch, s.schoolEpoch, s.denialEpoch);
  final result = await showScopedSheet<_Action>(
    c,
    (d) => SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const ShSheetHandle(),
            Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        c.tr('mobile.composeTitle'),
                        style: Theme.of(c).textTheme.titleMedium,
                      ),
                      if (s.currentSchool case final school?)
                        Text(
                          school.name,
                          style: Theme.of(c).textTheme.bodySmall,
                        ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: c.tr('common.close'),
                  style: IconButton.styleFrom(
                    backgroundColor: c.tokens.surfaceSunken,
                    minimumSize: const Size.square(28),
                    padding: EdgeInsets.zero,
                  ),
                  icon: const ShIcon(ShIconName.x, size: 17),
                  onPressed: () => Navigator.pop(d),
                ),
              ],
            ),
            if (c.allowed('editor'))
              Load(() => s.api.listReviewDrafts(limit: 1), (page, _) {
                final draft = page.items.firstOrNull;
                if (draft == null) return const SizedBox.shrink();
                final available = draft.targetName.trim().isNotEmpty;
                final contextLabel = draftContext(c, draft);
                return Material(
                  color: c.soft,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(11),
                    side: BorderSide(color: c.tokens.borderTint, width: .5),
                  ),
                  clipBehavior: Clip.antiAlias,
                  child: ShCompactRow(
                    available
                        ? c.tr('me.continueEditing')
                        : c.tr('me.reviewTabs.drafts'),
                    icon: ShIconName.squarePen,
                    caption: contextLabel,
                    trailing: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          c.tr('mobile.resume'),
                          style: TextStyle(
                            color: c.accent,
                            fontSize: 11.5,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                        ShIcon(
                          ShIconName.chevronRight,
                          size: 13,
                          color: c.accent,
                        ),
                      ],
                    ),
                    onTap: () => Navigator.pop<_Action>(d, (
                      route: available ? 'editor' : 'drafts',
                      label: '',
                      subtitle: null,
                      icon: ShIconName.history,
                      params: !available
                          ? {'tab': 'drafts'}
                          : {
                              'draft': draft.id,
                              'school': draft.school,
                              'id': draft.targetId,
                              'kind': draft.targetKind.value,
                            },
                    )),
                  ),
                );
              }),
            const SizedBox(height: 14),
            ShPairs([
              for (final a in actions)
                ShMatteCard(
                  Row(
                    spacing: 9,
                    children: [
                      ShIconTile(
                        a.icon,
                        size: 36,
                        tone: switch (a.route) {
                          'publish' => ShTile.blue,
                          'editor' => ShTile.orange,
                          'upload' => ShTile.green,
                          'wikiEditor' => ShTile.purple,
                          _ => ShTile.cyan,
                        },
                      ),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            Text(
                              a.label,
                              style: Theme.of(c).textTheme.titleMedium
                                  ?.copyWith(fontSize: 13.5),
                            ),
                            if (a.subtitle != null)
                              Text(
                                a.subtitle!,
                                style: Theme.of(c).textTheme.bodySmall
                                    ?.copyWith(
                                      fontSize: 11.5,
                                      color: c.tokens.label3,
                                    ),
                              ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  color: c.tokens.surfaceSunken,
                  onTap: () => Navigator.pop(d, a),
                ),
            ]),
            const SizedBox(height: 12),
          ],
        ),
      ),
    ),
  );
  if (result != null &&
      c.mounted &&
      !s.closing &&
      owner == (s.sessionEpoch, s.schoolEpoch, s.denialEpoch)) {
    c.visit(result.route, result.params);
  }
}

class _Dock extends StatefulWidget {
  const _Dock(this.shell);
  final StatefulNavigationShell shell;

  @override
  State<_Dock> createState() => _DockState();
}

class _DockState extends State<_Dock> {
  final scaffold = GlobalKey<ScaffoldState>();
  bool open = false;
  StatefulNavigationShell get shell => widget.shell;

  void select(BuildContext c, int i) {
    final active = shell.currentIndex == i;
    final nav = shell.route.branches[i].navigatorKey.currentState;
    if (active && nav?.canPop() == true) {
      shell.goBranch(i, initialLocation: true);
    } else if (active) {
      c.session.scrollTop.value = roots[i];
      c.session.scrollTop.value = null;
    } else {
      shell.goBranch(i);
      if (i == 0) c.session.homeRefresh.value++;
    }
  }

  @override
  Widget build(BuildContext c) => ListenableBuilder(
    listenable: c.session.navigation,
    builder: (c, _) {
      const icons = [
        ShIconName.house,
        ShIconName.bookOpen,
        ShIconName.messagesSquare,
        ShIconName.userRound,
      ];
      final visible = [0, if (studyEnabled(c)) 1, if (squareEnabled(c)) 2, 3];
      final create = _actions(c).isNotEmpty;
      Widget tab(int i) {
        final active = shell.currentIndex == i;
        final color = active
            ? (c.dark ? Colors.white : c.tokens.label)
            : c.tokens.label3;
        final icon = ShIcon(icons[i], filled: active, color: color, size: 20);
        return Expanded(
          child: Semantics(
            selected: active,
            button: true,
            child: InkWell(
              key: ValueKey('tab-${roots[i]}'),
              onTap: () => select(c, i),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  icon,
                  const SizedBox(height: 2),
                  Text(
                    c.title(roots[i]),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: color,
                      fontFamilyFallback: ShSharedTokens.font,
                      fontWeight: active ? FontWeight.w500 : FontWeight.w400,
                      fontSize: 9.5,
                      height: 1.15,
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      }

      return Scaffold(
        key: scaffold,
        drawerEnableOpenDragGesture: false,
        drawerScrimColor: const Color(0x85000000),
        drawer: ShSidebarDrawer(
          key: ValueKey((
            c.session.user?.id,
            c.session.schoolEpoch,
            c.session.denialEpoch,
          )),
        ),
        onDrawerChanged: (value) => setState(() => open = value),
        body: shell,
        bottomNavigationBar: AnimatedSlide(
          offset: open ? const Offset(0, 1.15) : Offset.zero,
          curve: Curves.easeOut,
          duration: const Duration(milliseconds: 180),
          child: ClipRect(
            child: BackdropFilter(
              filter: ImageFilter.blur(sigmaX: 16, sigmaY: 16),
              child: Material(
                color: c.dark
                    ? const Color(0xf5141416)
                    : const Color(0xf5ffffff),
                shape: Border(
                  top: BorderSide(
                    color: c.dark
                        ? const Color(0x14ffffff)
                        : const Color(0x1f3c3c43),
                    width: .5,
                  ),
                ),
                child: SafeArea(
                  top: false,
                  minimum: const EdgeInsets.only(bottom: 4),
                  child: SizedBox(
                    height:
                        ShSharedTokens.dockHeight +
                        (MediaQuery.textScalerOf(c)
                                    .scale(ShSharedTokens.textXs) -
                                ShSharedTokens.textXs)
                            .clamp(0, 28),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        for (final i in visible.where((i) => i < 2)) tab(i),
                        if (create)
                          Expanded(
                            child: Semantics(
                              button: true,
                              label: c.tr('nav.create'),
                              child: InkWell(
                                key: const ValueKey('compose'),
                                onTap: () => compose(c),
                                child: Center(
                                  child: Container(
                                    width: ShSharedTokens.composeWidth,
                                    height: ShSharedTokens.composeHeight,
                                    decoration: BoxDecoration(
                                      color: c.tokens.cBlue,
                                      boxShadow: const [
                                        BoxShadow(
                                          color: Color(0x732d5bff),
                                          offset: Offset(0, 2),
                                          blurRadius: 6,
                                          spreadRadius: -2,
                                        ),
                                      ],
                                      borderRadius: BorderRadius.circular(
                                        ShSharedTokens.composeRadius,
                                      ),
                                    ),
                                    alignment: Alignment.center,
                                    child: ShIcon(
                                      ShIconName.plus,
                                      size: 17,
                                      strokeWidth: 2.5,
                                      color: c.tokens.onAccent,
                                    ),
                                  ),
                                ),
                              ),
                            ),
                          ),
                        for (final i in visible.where((i) => i >= 2)) tab(i),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
    },
  );
}

class ShMenuButton extends StatelessWidget {
  const ShMenuButton({super.key, this.glass = false});
  final bool glass;
  @override
  Widget build(BuildContext c) {
    void open() => c
        .findAncestorStateOfType<_DockState>()
        ?.scaffold
        .currentState
        ?.openDrawer();
    final label = MaterialLocalizations.of(c).openAppDrawerTooltip;
    const icon = ShIcon(ShIconName.menu, size: 19);
    return glass
        ? ShGlassButton(icon, label, open)
        : ShNavButton(icon, label, open);
  }
}

class ShSidebarDrawer extends StatelessWidget {
  const ShSidebarDrawer({super.key});
  @override
  Widget build(BuildContext c) {
    final s = c.session;
    final school = s.currentSchool;
    // Only project registered, permitted entries. Shared destinations can be
    // exposed by several slots with different presentation metadata.
    final entries = c.distinctEntries(const [
      MobileSlot.profileIdentity,
      MobileSlot.meSummary,
      MobileSlot.profileServices,
      MobileSlot.homeServices,
    ]);
    void closeThen(VoidCallback action) {
      Scaffold.of(c).closeDrawer();
      action();
    }

    Widget shortcut(
      String route,
      ShIconName icon, {
      String? title,
      Map<String, String> params = const {},
    }) => ShCompactRow(
      title ?? c.title(route),
      icon: icon,
      onTap: () => closeThen(() => c.visit(route, params)),
    );
    Widget circle(String route, ShIconName icon, String label) => Expanded(
      child: InkWell(
        onTap: () => closeThen(() => c.visit(route)),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          spacing: 5,
          children: [
            Container(
              width: 42,
              height: 42,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: c.surface,
                boxShadow: c.tokens.shadowCard,
              ),
              child: ShIcon(icon, size: 18),
            ),
            Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 11.5),
            ),
          ],
        ),
      ),
    );
    return Drawer(
      width: (MediaQuery.sizeOf(c).width * .8).clamp(0, 310),
      backgroundColor: c.tokens.bg,
      elevation: 0,
      shape: const RoundedRectangleBorder(),
      child: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(11),
          child: Column(
            children: [
              Expanded(
                child: ListView(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  children: [
                    ShCard(
                      Row(
                        spacing: 8,
                        children: [
                          const ShIconTile(
                            ShIconName.bookOpen,
                            size: 32,
                            filled: true,
                          ),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  c.tr('brand.name'),
                                  style: const TextStyle(
                                    fontWeight: FontWeight.w500,
                                  ),
                                ),
                                Text(
                                  school?.name ?? c.tr('home.chooseSchool'),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: Theme.of(c).textTheme.labelSmall,
                                ),
                              ],
                            ),
                          ),
                          ConstrainedBox(
                            constraints: BoxConstraints(
                              maxWidth: MediaQuery.sizeOf(c).width * .26,
                            ),
                            child: ShMicroTag(
                              c.tr('mobile.switchSchool'),
                              tone: ShTone.accent,
                            ),
                          ),
                        ],
                      ),
                      onTap: () {
                        final host = Scaffold.of(c);
                        closeThen(() => ShSchoolPickerSheet.open(host.context));
                      },
                    ),
                    if (entries.isNotEmpty)
                      ShSectionGroup([
                        for (final e in entries)
                          ShCompactRow(
                            c.slotTitle(e),
                            icon: e.icon.glyph,
                            trailing: e.badgeKey == null
                                ? null
                                : Flexible(child: c.slotBadge(e)),
                            onTap: () =>
                                closeThen(() => c.visit(e.route, e.params)),
                          ),
                      ]),
                    ShSectionGroup([
                      if (c.enabled('schedule'))
                        shortcut('schedule', ShIconName.calendarDays),
                      if (c.enabled('drafts'))
                        shortcut(
                          'drafts',
                          ShIconName.penLine,
                          title: c.tr('me.reviews'),
                          params: {'tab': 'published'},
                        ),
                      if (c.enabled('resources'))
                        shortcut('resources', ShIconName.folderOpen),
                      if (c.enabled('favorites'))
                        shortcut('favorites', ShIconName.bookmark),
                      if (c.enabled('wiki'))
                        shortcut('wiki', ShIconName.bookOpen),
                    ]),
                    ShSectionGroup(
                      preferenceRows(c),
                      indent: ShCompactRow.titleInset,
                    ),
                  ],
                ),
              ),
              Row(
                children: [
                  if (c.enabled('schedule'))
                    circle(
                      'schedule',
                      ShIconName.calendarDays,
                      c.tr('mobile.timetable'),
                    ),
                  if (c.enabled('feedback'))
                    circle(
                      'feedback',
                      ShIconName.circleQuestionMark,
                      c.tr('mobile.help'),
                    )
                  else
                    circle(
                      'portal',
                      ShIconName.circleQuestionMark,
                      c.title('portal'),
                    ),
                  circle('settings', ShIconName.settings, c.title('settings')),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
