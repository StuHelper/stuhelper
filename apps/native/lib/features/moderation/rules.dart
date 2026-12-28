import '../../api/generated/api.dart';

final _board = RegExp(r'^wiki\.[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$');

bool queueGrant(Grant g) =>
    g.permission == 'moderation.decide' &&
    (g.groupId == '*' ||
        (g.school != '*' && g.module == 'wiki' && _board.hasMatch(g.groupId)));

typedef Scope = ({String school, String campus, String module});

typedef QueueScope = ({
  String school,
  String campus,
  String module,
  String groupId,
});

Set<QueueScope> moderationScopes(Principal? user, String school) {
  final grants = user?.grants.where(queueGrant) ?? <Grant>[];
  String specific(String v) => v == '*' ? '' : v;
  QueueScope scope(Grant g, String slug) => (
    school: slug,
    campus: specific(g.campus),
    module: specific(g.module),
    groupId: specific(g.groupId),
  );
  return {
    if (user?.isSuperAdmin == true)
      (school: school, campus: '', module: '', groupId: ''),
    for (final g in grants.where((g) => g.school == '*' || g.school == school))
      scope(g, school),
    for (final g in grants) scope(g, specific(g.school)),
    if (user?.isSuperAdmin == true)
      (school: '', campus: '', module: '', groupId: ''),
  };
}

bool allows(
  Principal? user,
  String permission,
  Scope scope, {
  String groupId = '*',
}) {
  if (user == null) return false;
  bool matches(String grant, String value) => grant == '*' || grant == value;
  return user.isSuperAdmin ||
      user.grants.any(
        (g) =>
            g.permission == permission &&
            matches(g.school, scope.school) &&
            matches(g.campus, scope.campus.isEmpty ? '*' : scope.campus) &&
            matches(g.module, scope.module) &&
            matches(g.groupId, groupId),
      );
}

// A card describes only presentation and access. All wire data comes from the generated models.
typedef CardTarget = ({
  Scope scope,
  String id,
  int revision,
  String state,
  String? reveal,
  List<String> extra,
});

CardTarget targetOf(Object model) => switch (model) {
  WikiPage p => (
    scope: (school: p.school, campus: p.campus, module: 'wiki'),
    id: p.id,
    revision: p.revision.versionNo,
    state: 'published',
    reveal: null,
    extra: const <String>[],
  ),
  Group g => (
    scope: (school: g.school, campus: g.campus ?? '', module: 'groups'),
    id: g.id,
    revision: g.revision,
    state: g.state.value,
    reveal: null,
    extra: const ['archive'],
  ),
  Review r => (
    scope: (school: r.school, campus: r.campus, module: 'reviews'),
    id: r.id,
    revision: r.revision,
    state: r.state.value,
    reveal: r.signed ? null : 'reviews',
    extra: [
      if (r.kind != ReviewKind.reply) r.featured ? 'unfeature' : 'feature',
    ],
  ),
  Resource r => (
    scope: (school: r.school, campus: r.campus, module: 'resources'),
    id: r.id,
    revision: r.revision,
    state: r.state,
    reveal: null,
    extra: const <String>[],
  ),
  CommunityPostObject p => (
    scope: (school: p.school, campus: p.campus, module: 'community'),
    id: p.id,
    revision: p.revision,
    state: p.state.value,
    reveal: p.anonymous ? 'community/posts' : null,
    extra: [p.pinned ? 'unpin' : 'pin', p.locked ? 'unlock' : 'lock'],
  ),
  CommunityComment r => (
    scope: (school: r.school, campus: r.campus, module: 'community'),
    id: r.id,
    revision: r.revision,
    state: r.state.value,
    reveal: r.anonymous ? 'community/comments' : null,
    extra: const <String>[],
  ),
  _ => throw ArgumentError('Unsupported moderation target'),
};

extension Rights on CardTarget {
  bool direct(Principal? p) =>
      scope.module != 'wiki' &&
      allows(
        p,
        '${scope.module}.moderate',
        scope,
        groupId: scope.module == 'groups' ? id : '*',
      );
  bool decide(Principal? p, {String board = ''}) {
    if (scope.module == 'wiki' && !_board.hasMatch(board)) return false;
    return allows(
      p,
      'moderation.decide',
      scope,
      groupId: scope.module == 'wiki' ? board : '*',
    );
  }

  bool canReveal(Principal? p) =>
      reveal != null && allows(p, '${scope.module}.author.read', scope);
  List<String> get actions => scope.module == 'wiki'
      ? const []
      : switch (state) {
          'withdrawn' || 'deleted' || 'archived' => [],
          'removed' => ['restore'],
          'hidden' => ['restore', 'remove'],
          'published' => ['hide', 'remove', ...extra],
          _ => [
            if (scope.module == 'reviews' || scope.module == 'groups')
              'approve',
            if (scope.module == 'reviews') 'reject',
            'remove',
          ],
        };
}

bool needsCategory(String action, KindSpec? kind, String module) {
  if (kind == null && module == 'community') return false;
  if (kind?.kind == 'wiki_submit' && action == 'approve') return false;
  if (kind?.module == 'wiki' && action == 'reject') return false;
  if (kind != null &&
      kind.quickApprove.isNotEmpty &&
      kind.quickApprove == action) {
    return false;
  }
  return const {'hide', 'reject', 'remove', 'archive'}.contains(action) ||
      kind != null && action == 'approve';
}

bool validReason(Principal? user, String reason) {
  final text = reason.trim();
  return user != null &&
      (user.isSuperAdmin || text.isNotEmpty) &&
      text.runes.length <= 500;
}

bool validDecision({
  required Principal? user,
  required List<String> actions,
  required String action,
  required String module,
  required String reason,
  KindSpec? kind,
  ViolationCategory? category,
}) =>
    validReason(user, reason) &&
    actions.contains(action) &&
    (!needsCategory(action, kind, module) || category != null);
