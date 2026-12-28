import '../../api/binary.gen.dart';
import '../../core/ui.dart';

final usernamePattern = RegExp(r'^[a-z][a-z0-9_]{2,31}$');

Widget publicProfile(BuildContext c) => PublicProfileCard(c.param('username'));

/// Fetch the projection even when previewing one's own profile. Drafts and
/// pending moderation results are never a source of public fields.
class PublicProfileCard extends StatelessWidget {
  const PublicProfileCard(this.username, {super.key, this.preview = false});
  final String username;
  final bool preview;

  @override
  Widget build(BuildContext c) {
    if (!usernamePattern.hasMatch(username)) return Text(c.tr('error.invalid'));
    final s = c.session;
    return ListenableBuilder(
      listenable: Listenable.merge([s.foreground, s.sensitive, s.locale]),
      builder: (context, _) {
        if (!s.foreground.value || !TickerMode.valuesOf(context).enabled) {
          return const SizedBox.shrink();
        }
        return Load(
          key: ValueKey((username, s.sessionEpoch, s.http.locale)),
          () async {
            final row = await s.api.publicProfile(username: username);
            if (row.username != username) throw const FormatException();
            return row;
          },
          (p, _) {
            final name = p.displayName.isEmpty ? p.username : p.displayName;
            final facts = [
              if (p.showBadge && (p.badge?.isNotEmpty ?? false)) p.badge!,
              if (p.showDepartment && (p.department?.isNotEmpty ?? false))
                p.department!,
              if (p.showGrade && (p.grade?.isNotEmpty ?? false)) p.grade!,
            ];
            return ShCard(
              StackList([
                Row(
                  children: [
                    ProfileAvatar(
                      username: p.username,
                      name: name,
                      url: p.avatarUrl,
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(name, style: Theme.of(c).textTheme.titleLarge),
                          Text('@$username', textDirection: TextDirection.ltr),
                          if (p.preferredSchool.isNotEmpty)
                            Text(
                              p.preferredSchool,
                              style: TextStyle(color: c.secondary),
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
                if (facts.isNotEmpty)
                  Wrap(
                    spacing: 8,
                    children: [
                      for (final fact in facts) Chip(label: Text(fact)),
                    ],
                  ),
                if (p.bio.isNotEmpty) Text(p.bio),
                if (s.user?.username == username)
                  for (final e in c.entries(MobileSlot.profileIdentity))
                    c.slotRow(e),
                if (preview)
                  TextButton(
                    onPressed: () =>
                        c.visit('publicProfile', {'username': username}),
                    child: Text(c.tr('profile.openPublic')),
                  ),
              ]),
            );
          },
        );
      },
    );
  }
}

class ProfileAvatar extends StatelessWidget {
  const ProfileAvatar({
    super.key,
    required this.name,
    required this.username,
    required this.url,
    this.revision,
  });

  final String name, username, url;
  final String? revision;

  @override
  Widget build(BuildContext c) {
    final s = c.session;
    final fallback = CircleAvatar(
      radius: 28,
      child: Text(name.characters.firstOrNull ?? '?'),
    );
    if (!usernamePattern.hasMatch(username) || url.isEmpty) return fallback;
    final hosted = BinaryEndpoint.getUserAvatar.template.replaceFirst(
      '{username}',
      username,
    );
    if (hosted != url && checkedWebUri(url) == null) return fallback;
    return ValueListenableBuilder(
      valueListenable: s.foreground,
      builder: (context, foreground, _) {
        if (!foreground || !TickerMode.valuesOf(context).enabled) {
          return fallback;
        }
        return ScopedPreview(
          key: ValueKey((username, url, revision)),
          path: url,
          school: '',
          revision: revision ?? username,
          mime: 'image/png',
          externalAvatar: url != hosted,
          fallback: fallback,
          display: (bytes, scope) => ClipOval(
            child: ShScopedImage(
              bytes: bytes,
              scope: scope,
              maxLongEdge: 256,
              fit: BoxFit.cover,
              width: 56,
              height: 56,
              loadingBuilder: (_) => fallback,
              errorBuilder: (_, _) => fallback,
            ),
          ),
        );
      },
    );
  }
}
