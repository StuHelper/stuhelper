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
    sensitive: true,
    titleKey: 'auth.login',
    member: false,
    view: (c) => ListenableBuilder(
      listenable: c.session.navigation,
      builder: (_, _) => LoginScreen(key: ValueKey(c.session.capabilities)),
    ),
  ),
  'consent': const AppRouteMeta(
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
    sliver: true,
    titleKey: 'me.reviewVotes',
    capability: 'reviews',
    view: reviewVotes,
  ),
  'myReview': const AppRouteMeta(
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
    sensitive: true,
    sliver: true,
    titleKey: 'favorites.title',
    capability: 'favorites',
    view: favorites,
  ),
  'notifications': const AppRouteMeta(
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

String routePath(BuildContext c, String name) {
  final root = GoRouterState.of(c).uri.pathSegments.first;
  if (!roots.contains(root) || roots.contains(name) || c.meta(name).sensitive) {
    return '/$name';
  }
  return '/$root/$name';
}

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
    // An inactive branch retains a private match list in StatefulShellRoute.
    // Drop only navigators that actually contain a school page.
    var changed = false;
    for (final (i, key) in branchKeys.indexed) {
      if (roots[i] == base.firstOrNull) continue;
      final pages = key.currentState?.widget.pages;
      if (pages != null &&
          pages.any((page) => all[page.name]?.schoolScoped == true)) {
        branchKeys[i] = GlobalKey<NavigatorState>();
        changed = true;
      }
    }

    // A root push can sit above a scoped branch, or vice versa. Rebuild the
    // current match list without either kind, retaining safe account pushes.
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
    if (changed) config.value = configuration();
  }

  String? redirect(BuildContext c, GoRouterState state) {
    final name = state.uri.pathSegments.lastOrNull;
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
    GoRoute page(String name, {required bool top}) {
      final meta = all[name]!;
      return GoRoute(
        path: top ? '/$name' : name,
        parentNavigatorKey: top ? rootNavigatorKey : null,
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
            title: title,
            actions: [
              if (!c.canPop() && name != 'consent')
                IconButton(
                  tooltip: c.tr('common.goHome'),
                  icon: const Icon(Icons.home_outlined),
                  onPressed: () => c.go('/campus'),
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
                    routes: [
                      for (final e in all.entries)
                        if (!roots.contains(e.key) && !e.value.sensitive)
                          page(e.key, top: false),
                    ],
                  ),
                ],
              ),
          ],
        ),
        for (final name in all.keys)
          if (!roots.contains(name)) page(name, top: true),
      ],
    );
  }
}

typedef _Action = ({
  String route,
  String label,
  IconData icon,
  Map<String, String> params,
});

List<_Action> _actions(BuildContext c) {
  if (c.session.closing) return [];
  return [
    for (final (route, key, icon) in const [
      ('publish', 'compose.post', Icons.forum_outlined),
      ('editor', 'compose.review', Icons.rate_review_outlined),
      ('upload', 'compose.resource', Icons.cloud_upload_outlined),
    ])
      if (c.enabled(route))
        (
          route: route,
          label: c.tr(key),
          icon: icon,
          params: const <String, String>{},
        ),
    for (final e in c.entries(MobileSlot.composeActions))
      (
        route: e.route,
        label: c.slotTitle(e),
        icon: e.icon.data,
        params: e.params,
      ),
  ].take(4).toList();
}

Future<void> compose(BuildContext c) async {
  final s = c.session;
  final result = await showModalBottomSheet<_Action>(
    context: c,
    useRootNavigator: true,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (d) => SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(ShSharedTokens.spacePage),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ShSectionHeader(c.tr('nav.create')),
            for (final a in _actions(c))
              ShCompactRow(
                a.label,
                icon: a.icon,
                onTap: () => Navigator.pop(d, a),
              ),
            if (c.allowed('editor'))
              Load(() => s.api.listReviewDrafts(limit: 1), (page, _) {
                final draft = page.items.firstOrNull;
                if (draft == null) return const SizedBox.shrink();
                final school = s.schools
                    .where((row) => row.slug == draft.school)
                    .firstOrNull;
                final target = draft.toJson()['target_name'];
                final available = target is String && target.trim().isNotEmpty;
                final contextLabel = c.tr('academic.draft.context', {
                  'school': school?.name ?? draft.school,
                  'target': available
                      ? target
                      : c.tr('academic.draft.targetUnavailable'),
                });
                return ShCompactRow(
                  available
                      ? c.tr('me.continueEditing')
                      : c.tr('me.reviewTabs.drafts'),
                  icon: Icons.history,
                  caption: contextLabel,
                  onTap: () => Navigator.pop<_Action>(d, (
                    route: available ? 'editor' : 'drafts',
                    label: '',
                    icon: Icons.history,
                    params: !available
                        ? {'tab': 'drafts'}
                        : {
                            'draft': draft.id,
                            'school': draft.school,
                            'id': draft.targetId,
                            'kind': draft.targetKind.value,
                          },
                  )),
                );
              }),
          ],
        ),
      ),
    ),
  );
  if (result != null && c.mounted && !s.closing) {
    c.visit(result.route, result.params);
  }
}

class _Dock extends StatelessWidget {
  const _Dock(this.shell);
  final StatefulNavigationShell shell;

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
        Icons.home_outlined,
        Icons.menu_book_outlined,
        Icons.forum_outlined,
        Icons.person_outline,
      ];
      final visible = [0, if (studyEnabled(c)) 1, if (squareEnabled(c)) 2, 3];
      final create = _actions(c).isNotEmpty;
      Widget tab(int i) {
        final active = shell.currentIndex == i;
        final color = active ? c.accent : c.secondary;
        final icon = Icon(icons[i], color: color, size: 23);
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
                  if (i == 3) ShBadge(child: icon) else icon,
                  Text(
                    c.title(roots[i]),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: color,
                      fontFamilyFallback: ShSharedTokens.font,
                      fontWeight: active ? FontWeight.w700 : FontWeight.w500,
                      fontSize: ShSharedTokens.textXs,
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      }

      return Scaffold(
        body: shell,
        bottomNavigationBar: Material(
          color: c.surface,
          child: SafeArea(
            top: false,
            child: SizedBox(
              height:
                  ShSharedTokens.dockHeight +
                  (MediaQuery.textScalerOf(c).scale(ShSharedTokens.textXs) -
                          ShSharedTokens.textXs)
                      .clamp(0, 48),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  for (final i in visible.where((i) => i < 2)) tab(i),
                  if (create)
                    Center(
                      child: IconButton.filled(
                        key: const ValueKey('compose'),
                        tooltip: c.tr('nav.create'),
                        style: IconButton.styleFrom(
                          backgroundColor: c.dark
                              ? ShDarkTokens.buttonFill
                              : ShLightTokens.buttonFill,
                          fixedSize: const Size.square(
                            ShSharedTokens.composeSize,
                          ),
                        ),
                        onPressed: () => compose(c),
                        icon: const Icon(Icons.add),
                      ),
                    ),
                  for (final i in visible.where((i) => i >= 2)) tab(i),
                ],
              ),
            ),
          ),
        ),
      );
    },
  );
}
