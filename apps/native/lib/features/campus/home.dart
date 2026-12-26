import '../../core/ui.dart';
import '../schedule/schedule.dart';

Widget home(BuildContext c) {
  final s = c.session;
  return Load(s.api.listSchools, (schools, reload) {
    final current = schools
        ?.where((school) => school.slug == c.school)
        .firstOrNull;
    return StackList([
      Text(s.user!.displayName, style: Theme.of(c).textTheme.headlineSmall),
      Text(c.tr('catalog.school'), style: Theme.of(c).textTheme.titleMedium),
      for (final school in schools ?? <SchoolSummary>[])
        Tile(
          school.name,
          caption: [
            school.code,
            school.description,
          ].where((v) => v.isNotEmpty).join(' · '),
          menu: current == school
              ? const Icon(Icons.check_circle)
              : const Icon(Icons.school_outlined),
          onTap: () => c.go(c.route('campus', {'school': school.slug})),
        ),
      if (current != null) ...[
        if (s.capabilities.contains('catalog')) nextClassDay(c),
        Text(current.campuses.map((campus) => campus.name).join(' · ')),
        FilledButton(
          onPressed: () => c.visit('courses'),
          child: Text(c.tr('catalog.directory')),
        ),
        OutlinedButton(
          onPressed: () => c.visit('community'),
          child: Text(c.tr('community.title')),
        ),
      ],
      TextButton(
        onPressed: () => c.visit('search'),
        child: Text(c.tr('catalog.global')),
      ),
      for (final ext in c.extensions)
        for (final entry in ext.meEntries)
          if ((entry.capability == null ||
                  s.capabilities.contains(entry.capability)) &&
              (!ext.routes.containsKey(entry.routeName) ||
                  (ext.routes[entry.routeName]!.allows(s) &&
                      (!ext.routes[entry.routeName]!.school ||
                          current != null))))
            ListTile(
              title: Text(c.tr(entry.titleKey)),
              onTap: () => c.visit(entry.routeName),
            ),
      if (s.capabilities.contains('notifications'))
        Load(
          s.api.getNotificationUnreadCount,
          (value, _) => ListTile(
            leading: const Icon(Icons.notifications_none),
            title: Text(c.tr('notifications.unread', {'count': value.count})),
            onTap: () => c.visit('notifications'),
          ),
        ),
    ]);
  });
}
