import '../features/account/account.dart';
import '../features/account/grants.dart';
import '../features/catalog/compare.dart';
import '../features/feedback/tickets.dart';
import '../features/auth/login.dart';
import '../features/legal/reading.dart';
import '../features/campus/home.dart';
import '../features/catalog/catalog.dart';
import '../features/community/posts.dart';
import '../features/favorites/favorites.dart';
import '../features/groups/groups.dart';
import '../features/moderation/triage.dart';
import '../features/moderation/rules.dart' show queueGrant;
import '../features/notifications/inbox.dart';
import '../features/resources/resources.dart';
import '../features/reviews/editor.dart';
import '../features/reviews/reviews.dart';
import '../features/schedule/schedule.dart';
import '../features/wiki/wiki.dart';
import 'ui.dart';

class AppRouteMeta {
  const AppRouteMeta({
    required this.titleKey,
    required this.view,
    this.menu = false,
    this.member = true,
    this.permission,
    this.globalScope = false,
    this.capability,
    this.school = false,
  });
  final String titleKey;
  final WidgetBuilder view;
  final bool menu, member, globalScope, school;
  final String? permission, capability;
  bool allows(SessionController s) {
    final p = s.user;
    if (member && p == null ||
        capability != null && !s.capabilities.contains(capability)) {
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
    titleKey: 'auth.login',
    member: false,
    view: (c) => ListenableBuilder(
      listenable: c.session.navigation,
      builder: (_, _) => LoginScreen(key: ValueKey(c.session.capabilities)),
    ),
  ),
  'consent': const AppRouteMeta(titleKey: 'consent.title', view: consent),
  'legalReading': AppRouteMeta(
    titleKey: 'legal.title',
    view: (c) => LegalReading(
      slug: c.param('slug'),
      key: ValueKey((c.param('slug'), c.session.http.locale)),
    ),
  ),
  'campus': const AppRouteMeta(titleKey: 'nav.campus', menu: true, view: home),
  'search': const AppRouteMeta(
    titleKey: 'search.title',
    menu: true,
    view: search,
    capability: 'search',
  ),
  'courses': AppRouteMeta(
    titleKey: 'nav.courses',
    menu: true,
    school: true,
    capability: 'catalog',
    view: (c) => catalog(c),
  ),
  'teachers': AppRouteMeta(
    titleKey: 'nav.teachers',
    menu: true,
    school: true,
    capability: 'catalog',
    view: (c) => catalog(c, teachers: true),
  ),
  'schedule': const AppRouteMeta(
    titleKey: 'schedule.title',
    menu: true,
    school: true,
    capability: 'catalog',
    view: schedule,
  ),
  'subject': const AppRouteMeta(
    titleKey: 'academic.subject.facts',
    capability: 'catalog',
    view: subject,
  ),
  'teacherHomepage': const AppRouteMeta(
    titleKey: 'teacherHomepage.title',
    capability: 'catalog',
    view: teacherHomepage,
  ),
  'reviews': AppRouteMeta(
    titleKey: 'browse.reviews',
    menu: true,
    school: true,
    capability: 'reviews',
    view: (c) => reviewList(c, school: c.school),
  ),
  'review': const AppRouteMeta(
    titleKey: 'browse.reviews',
    capability: 'reviews',
    view: review,
  ),
  'drafts': const AppRouteMeta(
    titleKey: 'me.reviews',
    menu: true,
    capability: 'reviews',
    view: drafts,
  ),
  'editor': const AppRouteMeta(
    titleKey: 'academic.launcher.write',
    school: true,
    capability: 'reviews',
    view: editor,
  ),
  'wiki': const AppRouteMeta(
    titleKey: 'wiki.title',
    menu: true,
    school: true,
    capability: 'wiki',
    view: wiki,
  ),
  'wikiPage': const AppRouteMeta(
    titleKey: 'search.kinds.wiki',
    school: true,
    capability: 'wiki',
    view: wikiPage,
  ),
  'resources': const AppRouteMeta(
    titleKey: 'resources.title',
    menu: true,
    school: true,
    capability: 'resources',
    view: resources,
  ),
  'resource': AppRouteMeta(
    titleKey: 'search.kinds.resource',
    capability: 'resources',
    view: (_) => const ResourceScreen(),
  ),
  'upload': const AppRouteMeta(
    titleKey: 'resources.new',
    capability: 'resources',
    school: true,
    view: upload,
  ),
  'community': const AppRouteMeta(
    titleKey: 'community.title',
    capability: 'community',
    menu: true,
    school: true,
    view: feed,
  ),
  'post': const AppRouteMeta(
    titleKey: 'search.kinds.post',
    capability: 'community',
    view: post,
  ),
  'publish': const AppRouteMeta(
    titleKey: 'community.new',
    capability: 'community',
    school: true,
    view: publish,
  ),
  'groups': const AppRouteMeta(
    titleKey: 'groups.title',
    capability: 'groups',
    menu: true,
    school: true,
    view: groups,
  ),
  'group': const AppRouteMeta(
    titleKey: 'groups.title',
    capability: 'groups',
    view: group,
  ),
  'grants': const AppRouteMeta(
    titleKey: 'openPlatform.authorizedApps.title',
    menu: true,
    capability: 'open_platform',
    view: grants,
  ),
  'recentCourses': const AppRouteMeta(
    titleKey: 'compare.recentCourses',
    menu: true,
    capability: 'catalog',
    view: recentCourses,
  ),
  'compare': AppRouteMeta(
    titleKey: 'compare.title',
    menu: true,
    school: true,
    capability: 'reviews',
    view: (_) => const CourseCompare(),
  ),
  'reviewVotes': const AppRouteMeta(
    titleKey: 'me.reviewVotes',
    menu: true,
    capability: 'reviews',
    view: reviewVotes,
  ),
  'myReview': const AppRouteMeta(
    titleKey: 'me.reviews',
    capability: 'reviews',
    view: myReview,
  ),
  'feedback': const AppRouteMeta(
    titleKey: 'feedback.title',
    menu: true,
    capability: 'feedback',
    view: feedbackTickets,
  ),
  'feedbackDetail': const AppRouteMeta(
    titleKey: 'feedback.detailTitle',
    capability: 'feedback',
    view: feedbackDetail,
  ),
  'favorites': const AppRouteMeta(
    titleKey: 'favorites.title',
    menu: true,
    capability: 'favorites',
    view: favorites,
  ),
  'notifications': const AppRouteMeta(
    titleKey: 'notifications.title',
    menu: true,
    capability: 'notifications',
    view: inbox,
  ),
  'triage': AppRouteMeta(
    titleKey: 'capability.moderation',
    menu: true,
    capability: 'moderation',
    permission: 'moderation.decide',
    view: (_) => const ModerationTriageScreen(),
  ),
  'profile': const AppRouteMeta(
    titleKey: 'profile.title',
    menu: true,
    view: profile,
  ),
  'devices': const AppRouteMeta(
    titleKey: 'devices.title',
    menu: true,
    view: devices,
  ),
  'settings': const AppRouteMeta(
    titleKey: 'account.menu.settings',
    menu: true,
    member: false,
    view: settings,
  ),
};

GoRouter createRouter(
  SessionController s, {
  List<StuHelperNativeExtension> extensions = const [],
}) {
  final allRoutes = <String, AppRouteMeta>{
    ...routes,
    for (final ext in extensions) ...ext.routes,
  };
  Uri? afterConsent;
  return GoRouter(
    initialLocation: '/campus',
    overridePlatformDefaultLocation: true,
    refreshListenable: s.navigation,
    redirect: (context, state) {
      final name = state.uri.pathSegments.firstOrNull;
      final meta = allRoutes[name];
      if (s.user == null) {
        afterConsent = null;
        if (meta?.member != false) return '/auth';
      }
      if (s.user?.consentRequired == true) {
        if (name == 'consent' || name == 'legalReading') return null;
        if (name != 'auth' && meta != null) afterConsent = state.uri;
        return '/consent';
      }
      if (s.user != null && (name == 'auth' || name == 'consent')) {
        final target = afterConsent;
        afterConsent = null;
        return target?.toString() ?? '/campus';
      }
      final school = state.uri.queryParameters['school'] ?? '';
      if (meta == null || !meta.allows(s) || meta.school && school.isEmpty) {
        return '/campus';
      }
      s.http.school = school;
      return null;
    },
    routes: [
      for (final entry in allRoutes.entries)
        GoRoute(
          path: '/${entry.key}',
          builder: (c, state) {
            final meta = entry.value;
            if (entry.key == 'triage') return meta.view(c);
            final school = state.uri.queryParameters['school'] ?? '';
            final menu = s.user != null && !s.user!.consentRequired;
            return Scaffold(
              key: ValueKey((s.sessionEpoch, state.uri)),
              appBar: AppBar(
                title: Text(c.tr(meta.titleKey)),
                actions: [
                  if (menu && entry.key != 'campus')
                    IconButton(
                      icon: const Icon(Icons.home_outlined),
                      tooltip: c.tr('common.goHome'),
                      onPressed: () => c.go(c.route('campus')),
                    ),
                ],
              ),
              drawer: !menu
                  ? null
                  : Drawer(
                      child: SafeArea(
                        child: ListView(
                          children: [
                            ListTile(
                              leading: const Icon(Icons.school_outlined),
                              title: Text(c.tr('brand.name')),
                              subtitle: Text(school),
                            ),
                            const Divider(),
                            for (final item in allRoutes.entries)
                              if (item.value.menu &&
                                  item.value.allows(s) &&
                                  (!item.value.school || school.isNotEmpty))
                                ListTile(
                                  selected: item.key == entry.key,
                                  title: Text(c.tr(item.value.titleKey)),
                                  onTap: () {
                                    Navigator.of(c).pop();
                                    if (item.key == 'triage') {
                                      c.visit(item.key);
                                    } else {
                                      c.go(c.route(item.key));
                                    }
                                  },
                                ),
                            for (final ext in extensions)
                              for (final me in ext.meEntries)
                                if ((me.capability == null ||
                                        s.capabilities.contains(
                                          me.capability,
                                        )) &&
                                    allRoutes[me.routeName]?.menu != true &&
                                    (allRoutes[me.routeName] == null ||
                                        (allRoutes[me.routeName]!.allows(s) &&
                                            (!allRoutes[me.routeName]!.school ||
                                                school.isNotEmpty))))
                                  ListTile(
                                    selected: me.routeName == entry.key,
                                    title: Text(c.tr(me.titleKey)),
                                    onTap: () {
                                      Navigator.of(c).pop();
                                      c.go(c.route(me.routeName));
                                    },
                                  ),
                            Run(c.tr('auth.logout'), s.logout),
                          ],
                        ),
                      ),
                    ),
              body: SafeArea(
                child: entry.key == 'legalReading'
                    ? meta.view(c)
                    : ListView(
                        padding: const EdgeInsetsDirectional.all(16),
                        children: [meta.view(c)],
                      ),
              ),
            );
          },
        ),
    ],
  );
}
