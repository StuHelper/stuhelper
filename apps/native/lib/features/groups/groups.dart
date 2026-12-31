import 'package:flutter/services.dart' show Clipboard, ClipboardData;

import '../../core/ui.dart';
import '../community/fields.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

Widget joinByInvite(BuildContext c, [VoidCallback? refresh]) => _GroupWrite(
  (_, _, write) => Run(c.tr('groups.joinByInvite'), () async {
    final s = c.session, generation = s.sensitive.value;
    final code = await prompt(c, c.tr('groups.fields.inviteCode'));
    if (code == null ||
        !c.mounted ||
        s.closing ||
        generation != s.sensitive.value) {
      return;
    }
    if (code.length < 12 || code.length > 128) throw const FormatException();
    await write.run(code, (key) async {
      final result = await s.api.joinGroupByInvite(
        idempotencyKey: key,
        body: JoinByInviteBody(code: code),
      );
      if (c.mounted && generation == s.sensitive.value) {
        c.toast('groups.joined');
        await c.push<void>(c.route('group', {'code': result.shortCode}));
        if (c.mounted && generation == s.sensitive.value) refresh?.call();
      }
    });
  }),
);

// Each action owns its retry key across rebuilds and repeat sheet openings.
class _GroupWrite extends StatefulWidget {
  const _GroupWrite(this.buildAction, {super.key});
  final Widget Function(BuildContext, StateSetter, CommunityWrite) buildAction;
  @override
  State<_GroupWrite> createState() => _GroupWriteState();
}

class _GroupWriteState extends State<_GroupWrite> {
  final write = CommunityWrite();
  @override
  Widget build(BuildContext c) => widget.buildAction(c, setState, write);
}

String _effectiveJoinMode(Group g) =>
    g.visibility == GroupVisibility.membersOnly
    ? 'invite_only'
    : g.joinMode.value;

String _details(BuildContext c, Group g, {bool row = false}) => [
  if (!row && g.description.isNotEmpty) g.description,
  [
    c.tr('groups.states.${g.state.value}'),
    c.tr('groups.kinds.${g.kind.value}'),
    c.tr('groups.joinModes.${_effectiveJoinMode(g)}'),
    c.tr('groups.visibilities.${g.visibility.value}'),
    if (g.myRole?.value.isNotEmpty == true)
      c.tr('groups.roles.${g.myRole!.value}'),
  ].join(' · '),
  if (row)
    ['#${g.shortCode}', for (final tag in g.tags) '#$tag'].join(' ')
  else ...[
    '\u2066#${g.shortCode}\u2069 · \u2066${g.memberCount} / ${g.memberLimit}\u2069',
    if (g.tags.isNotEmpty) g.tags.map((t) => '#$t').join(' '),
  ],
  if (g.decisionReason?.isNotEmpty == true)
    c.tr('groups.decisionReason', {'reason': g.decisionReason}),
].join('\n');

Widget groups(BuildContext c) => const _Directory();

Widget squareGroups(Widget tabs) => Builder(
  builder: (c) => _Directory(key: ValueKey(c.school), tabs: tabs),
);

class _GroupRow extends StatelessWidget {
  const _GroupRow(this.group, this.refresh, {required this.detailed});
  final bool detailed;
  final Group group;
  final VoidCallback refresh;

  @override
  Widget build(BuildContext c) {
    final g = group;
    return InkWell(
      onTap: () async {
        await c.push<void>(
          c.route('group', {'code': g.shortCode, 'school': g.school}),
        );
        if (c.mounted) refresh();
      },
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 4,
          children: [
            Row(
              spacing: 9,
              children: [
                ShIconTile(
                  ShIconName.usersRound,
                  size: 40,
                  tone: ShTile
                      .values[ShGradients.hash(g.id) % ShTile.values.length],
                ),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        g.name,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontWeight: FontWeight.w500),
                      ),
                      if (g.description.isNotEmpty || !detailed)
                        Text(
                          g.description.isEmpty
                              ? c.tr('groups.kinds.${g.kind.value}')
                              : g.description,
                          maxLines: detailed ? 2 : 1,
                          overflow: TextOverflow.ellipsis,
                          style: Theme.of(c).textTheme.bodySmall,
                        ),
                    ],
                  ),
                ),
                ShMicroTag('\u2066${g.memberCount} / ${g.memberLimit}\u2069'),
                ?moderationMenu(c, g, refresh),
                ShIcon(
                  ShIconName.chevronRight,
                  size: 14,
                  color: c.tokens.label3,
                ),
              ],
            ),
            if (detailed)
              Padding(
                padding: const EdgeInsetsDirectional.only(start: 49),
                child: Text(
                  _details(c, g, row: true),
                  style: Theme.of(c).textTheme.bodySmall,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _Directory extends StatefulWidget {
  const _Directory({super.key, this.tabs});
  final Widget? tabs;
  @override
  State<_Directory> createState() => _DirectoryState();
}

class _DirectoryState extends State<_Directory> {
  late final session = context.session;
  late int denialEpoch;
  bool mine = false;
  bool blocked = false;
  bool initialLoad = true;
  // Only a successful page in the current authorization epoch shows filters.
  bool resolved = false;
  String campus = '', kind = '', query = '';
  int reset = 0;

  @override
  void initState() {
    super.initState();
    denialEpoch = session.denialEpoch;
    if (widget.tabs != null) session.sensitive.addListener(invalidate);
  }

  void invalidate() {
    if (denialEpoch == session.denialEpoch) return;
    denialEpoch = session.denialEpoch;
    setState(() => initialLoad = blocked = resolved = false);
  }

  @override
  void dispose() {
    if (widget.tabs != null) session.sensitive.removeListener(invalidate);
    super.dispose();
  }

  void refresh() => setState(() {
    blocked = resolved = false;
    reset++;
  });

  void directoryLoaded() {
    if (resolved && !blocked) return;
    setState(() {
      initialLoad = false;
      resolved = true;
      blocked = false;
    });
  }

  void directoryError(Object? error) {
    if (initialLoad && error != null) setState(() => initialLoad = false);
    if (!blocked && statusOf(error) == 403) {
      setState(() => blocked = true);
    }
  }

  @override
  Widget build(BuildContext c) {
    final api = c.session.api, school = c.school, campuses = schoolCampuses(c);
    final tabs = widget.tabs;
    final square = tabs != null;
    final directoryEntries = square
        ? const <NativeSlotEntry>[]
        : c.entries(MobileSlot.groupsDirectory);
    final kinds = {
      for (final k in ListSchoolGroupsKind.values)
        k.value: c.tr('groups.kinds.${k.value}'),
    };
    final listing = Pages<Group>(
      (cursor) async {
        final page = mine
            ? await api.listMyGroups(cursor: cursor, limit: 20)
            : await api.listSchoolGroups(
                school: school,
                q: query.isEmpty ? null : query,
                campus: campus.isEmpty ? null : campus,
                kind: kind.isEmpty ? null : ListSchoolGroupsKind.fromJson(kind),
                cursor: cursor,
                limit: 20,
              );
        return (items: page.items, next: page.nextCursor);
      },
      (g, refresh) => _GroupRow(g, refresh, detailed: !square),
      grouped: true,
      indent: 61,
      key: ValueKey((mine, school, kind, campus, query, reset)),
      emptyKey: mine ? 'groups.emptyMine' : 'groups.empty',
      onError: square && !mine ? directoryError : null,
      onLoaded: square ? directoryLoaded : null,
    );

    Future<void> filter() async {
      var nextCampus = campus, nextQuery = query, nextKind = kind, revision = 0;
      final applied = await ShFilterSheet.open(
        c,
        reset: () {
          nextCampus = nextQuery = nextKind = '';
          revision++;
        },
        builder: (sheet, set) => Column(
          children: [
            if (square)
              Input(
                c.tr('groups.searchPlaceholder'),
                (v) => nextQuery = v,
                initial: nextQuery,
                key: ValueKey(revision),
              )
            else
              ShSelectRow(c.tr('groups.kind'), nextKind, {
                '': c.tr('common.all'),
                ...kinds,
              }, (v) => set(() => nextKind = v)),
            if (campuses.isNotEmpty)
              ShSelectRow(c.tr('catalog.campus'), nextCampus, {
                '': c.tr('common.all'),
                for (final item in campuses) item.slug: item.name,
              }, (v) => set(() => nextCampus = v)),
            if (square)
              ShCompactRow(
                '${c.tr('groups.new')} · ${c.tr('groups.joinByInvite')}',
                icon: ShIconName.usersRound,
                onTap: () {
                  Navigator.pop(sheet);
                  c.visit('groups');
                },
              ),
          ],
        ),
      );
      if (mounted && applied) {
        setState(() {
          mine = false;
          campus = nextCampus;
          query = nextQuery.trim();
          kind = nextKind;
        });
      }
    }

    final count = [
      query,
      campus,
      if (!square) kind,
    ].where((v) => v.isNotEmpty).length;
    return slivers([
      if (square)
        PinnedHeaderSliver(
          child: blocked || !resolved
              ? ShSquareHeader(tabs)
              : ShSquareHeader(
                  tabs,
                  filter: filter,
                  count: mine ? 0 : count,
                  channels: ShFilterChipBar(
                    {
                      '': c.tr('common.all'),
                      'mine': c.tr('groups.tabs.mine'),
                      ...kinds,
                    },
                    mine ? 'mine' : kind,
                    flat: true,
                    (v) => setState(() {
                      mine = v == 'mine';
                      kind = mine ? '' : v;
                    }),
                  ),
                ),
        ),
      if (square && initialLoad && !blocked)
        box(
          const SizedBox(
            height: 44,
            child: Center(child: ShSkeleton(height: 24)),
          ),
        ),
      if (square && resolved && !blocked && !c.session.closing)
        box(
          Wrap(
            alignment: WrapAlignment.center,
            children: [
              Run(
                c.tr('groups.new'),
                () => editPanel(
                  c,
                  c.tr('groups.new'),
                  groupForm(c, refresh: refresh),
                ),
                prefix: ShIconName.plus,
              ),
              joinByInvite(c, refresh),
            ],
          ),
        )
      else if (!square)
        box(
          Padding(
            padding: const EdgeInsets.fromLTRB(10, 8, 10, 0),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (directoryEntries.isNotEmpty)
                  ShSectionGroup([
                    for (final entry in directoryEntries) c.slotRow(entry),
                  ]),
                ShCard(
                  Column(
                    spacing: 6,
                    children: [
                      if (!c.session.closing)
                        Row(
                          spacing: 8,
                          children: [
                            Expanded(
                              child: Run(
                                c.tr('groups.new'),
                                () => editPanel(
                                  c,
                                  c.tr('groups.new'),
                                  groupForm(c, refresh: refresh),
                                ),
                                filled: true,
                                prefix: ShIconName.plus,
                              ),
                            ),
                            Expanded(child: joinByInvite(c, refresh)),
                          ],
                        ),
                      ShTabBar(
                        {
                          'school': c.tr('groups.tabs.directory'),
                          'mine': c.tr('groups.tabs.mine'),
                        },
                        mine ? 'mine' : 'school',
                        (value) => setState(() => mine = value == 'mine'),
                      ),
                      if (!mine)
                        Row(
                          spacing: 6,
                          children: [
                            Expanded(
                              child: ShSearchField(
                                key: ValueKey((reset, query)),
                                hint: c.tr('groups.searchPlaceholder'),
                                initial: query,
                                onSubmit: (v) => setState(() => query = v),
                              ),
                            ),
                            ShFilterButton(count, filter, compact: true),
                          ],
                        ),
                    ],
                  ),
                  gap: 0,
                  inset: 10,
                ),
              ],
            ),
          ),
        ),
      if (mine)
        ScopedRouteContent<void>(
          'groups',
          ProtectedContentScope.sliver(child: listing),
        )
      else
        listing,
    ]);
  }
}

bool _owner(Group g) => g.myRole == GroupMyRole.owner && g.mine == true;
bool _editable(Group g) =>
    _owner(g) &&
    (g.state == GroupState.published || g.state == GroupState.pending);

Widget groupForm(BuildContext c, {Group? group, VoidCallback? refresh}) {
  final s = c.session, school = c.school, generation = s.sensitive.value;
  final campuses = schoolCampuses(c);
  var name = group?.name ?? '',
      description = group?.description ?? '',
      tags = group?.tags.join(', ') ?? '',
      limit = (group?.memberLimit ?? 200).toString(),
      campus = '',
      mode = group == null ? 'open' : _effectiveJoinMode(group),
      kind = group?.kind.value ?? 'study',
      visibility = group?.visibility.value ?? 'school';
  bool current(BuildContext context) =>
      context.mounted &&
      c.mounted &&
      generation == s.sensitive.value &&
      s.member &&
      !s.closing;
  int minimum() => (group?.memberCount ?? 2).clamp(2, 2000);
  String? limitError(String? value) {
    try {
      numberIn(value ?? '', minimum(), 2000);
      return null;
    } on FormatException {
      return "${c.tr('groups.fields.memberLimit')} · \u2066${minimum()}–2000\u2069";
    }
  }

  Future<void> submit(
    BuildContext context,
    CommunityWrite write, {
    bool archive = false,
  }) async {
    if (!current(context) || (group != null && !_editable(group))) return;
    if (archive &&
        (group?.state != GroupState.published ||
            !await confirm(context, 'groups.archiveAction') ||
            !context.mounted ||
            !current(context))) {
      return;
    }
    if (!archive) {
      final invalid = Form.maybeOf(context)?.validateGranularly();
      if (invalid != null && invalid.isNotEmpty) {
        final field = invalid.first;
        if (field.mounted) {
          await Scrollable.ensureVisible(field.context, alignment: .35);
        }
        return;
      }
    }
    if (!archive &&
        (name.trim().runes.length < 2 ||
            name.trim().runes.length > 80 ||
            description.trim().runes.length > 2000)) {
      throw const FormatException();
    }
    final switchingToMembersOnly =
        !archive &&
        group != null &&
        group.visibility != GroupVisibility.membersOnly &&
        visibility == 'members_only';
    if (switchingToMembersOnly &&
        (!await confirm(context, 'groups.membersOnlyCancelRequestsHint') ||
            !context.mounted ||
            !current(context))) {
      return;
    }
    final effectiveMode = visibility == 'members_only' ? 'invite_only' : mode;
    final memberLimit = archive
        ? null
        : numberIn(
            limit,
            group != null && group.memberCount > 2 ? group.memberCount : 2,
            2000,
          );
    final labels = archive ? null : parseTags(tags, max: 6, length: 32);
    final create = group == null
        ? CreateGroupBody(
            name: name.trim(),
            description: description.trim(),
            kind: CreateGroupBodyKind.fromJson(kind),
            joinMode: CreateGroupBodyJoinMode.fromJson(effectiveMode),
            visibility: CreateGroupBodyVisibility.fromJson(visibility),
            campusId: campus.isEmpty ? null : campus,
            memberLimit: memberLimit!,
            tags: labels!,
          )
        : null;
    final update = group == null
        ? null
        : archive
        ? UpdateGroupBody(expectedRevision: group.revision, archive: true)
        : UpdateGroupBody(
            expectedRevision: group.revision,
            name: name.trim(),
            description: description.trim(),
            kind: UpdateGroupBodyKind.fromJson(kind),
            joinMode: UpdateGroupBodyJoinMode.fromJson(effectiveMode),
            visibility: UpdateGroupBodyVisibility.fromJson(visibility),
            memberLimit: memberLimit,
            tags: labels,
          );
    await write.run(create?.toJson() ?? update!.toJson(), (key) async {
      final receipt = group == null
          ? await s.api.createGroup(
              school: school,
              idempotencyKey: key,
              body: create!,
            )
          : await s.api.updateGroup(
              id: group.id,
              idempotencyKey: key,
              body: update!,
            );
      if (!context.mounted || !current(context)) return;
      context.pop();
      c.toast(
        archive
            ? 'groups.archived'
            : group == null
            ? 'groups.created'
            : 'groups.saved',
      );
      if (group == null) {
        await c.push<void>(
          c.route('group', {'school': school, 'code': receipt.shortCode}),
        );
        if (c.mounted && generation == s.sensitive.value) refresh?.call();
      }
    });
  }

  return _GroupWrite(
    (context, set, write) {
      final membersOnly = visibility == 'members_only';
      final switchingToMembersOnly =
          group != null &&
          group.visibility != GroupVisibility.membersOnly &&
          membersOnly;
      return StackList([
        Input(
          c.tr('groups.fields.name'),
          (v) => name = v,
          initial: name,
          validator: (v) {
            final n = v?.trim().runes.length ?? 0;
            return n >= 2 && n <= 80
                ? null
                : "${c.tr('groups.fields.name')} · \u20662–80\u2069";
          },
        ),
        Input(
          c.tr('groups.fields.description'),
          (v) => description = v,
          initial: description,
          validator: (v) => (v?.trim().runes.length ?? 0) > 2000
              ? "${c.tr('groups.fields.description')} · 2000"
              : null,
          multiline: true,
        ),
        Input(
          '${c.tr('groups.fields.tags')} · 6',
          (v) => tags = v,
          initial: tags,
          validator: (v) {
            try {
              parseTags(v ?? '', max: 6, length: 32);
              return null;
            } on FormatException {
              return c.tr('tags.hint', {'max': 6});
            }
          },
          multiline: true,
        ),
        Input(
          '${c.tr('groups.fields.memberLimit')} · \u2066${minimum()}–2000\u2069',
          (v) => limit = v,
          validator: limitError,
          initial: limit,
        ),
        if (group == null && campuses.isNotEmpty)
          Choice(c.tr('catalog.campus'), campus, {
            '': c.tr('common.notSpecified'),
            for (final item in campuses) item.id: item.name,
          }, (v) => set(() => campus = v)),
        Choice(c.tr('groups.kind'), kind, {
          for (final v in CreateGroupBodyKind.values)
            v.value: c.tr('groups.kinds.${v.value}'),
        }, (v) => set(() => kind = v)),
        Choice(
          c.tr('groups.fields.joinMode'),
          membersOnly ? 'invite_only' : mode,
          {
            for (final v in CreateGroupBodyJoinMode.values)
              v.value: c.tr('groups.joinModes.${v.value}'),
          },
          (v) => set(() => mode = v),
          enabled: !membersOnly,
        ),
        if (membersOnly)
          Text(
            c.tr('groups.membersOnlyInviteHint'),
            style: Theme.of(context).textTheme.bodySmall,
          ),
        Choice(c.tr('groups.fields.visibility'), visibility, {
          for (final v in CreateGroupBodyVisibility.values)
            v.value: c.tr('groups.visibilities.${v.value}'),
        }, (v) => set(() {
          visibility = v;
          if (v == 'members_only') mode = 'invite_only';
        })),
        if (switchingToMembersOnly)
          Text(
            c.tr('groups.membersOnlyCancelRequestsHint'),
            style: TextStyle(color: context.tokens.warning),
          ),
        Run(c.tr('common.submit'), () => submit(context, write), filled: true),
        if (group?.state == GroupState.published)
          Run(
            c.tr('groups.archiveAction'),
            () => submit(context, write, archive: true),
          ),
        TextButton(
          onPressed: () => Navigator.maybePop(context),
          child: Text(c.tr('common.cancel')),
        ),
      ]);
    },
  );
}

Widget group(BuildContext c) {
  final code = c.param('code');
  if (!shortCodePattern.hasMatch(code)) {
    return box(ShEmptyState(c.tr('error.invalid')));
  }
  return _GroupDetail(code);
}

class _GroupDetail extends StatefulWidget {
  const _GroupDetail(this.code);
  final String code;
  @override
  State<_GroupDetail> createState() => _GroupDetailState();
}

class _GroupDetailState extends State<_GroupDetail> {
  String tab = 'announcements',
      managementTab = 'requests',
      requestState = 'pending';
  final write = CommunityWrite();
  @override
  Widget build(BuildContext c) {
    final s = c.session, api = s.api;
    return Load.sliver(() => api.getGroup(id: widget.code), (g, refresh) {
      final owner = _owner(g),
          published = g.state == GroupState.published,
          archived = g.state == GroupState.archived;
      final manager = owner || g.myRole == GroupMyRole.admin;
      final full = g.memberCount >= g.memberLimit;
      final member = g.myRole?.value.isNotEmpty == true;
      final effectiveJoinMode = g.visibility == GroupVisibility.membersOnly
          ? GroupJoinMode.inviteOnly
          : g.joinMode;
      final manage =
          manager &&
          (published || archived || (owner && g.state != GroupState.removed));
      final canManage = manager && published && !s.closing;
      final pending =
          !member &&
          published &&
          effectiveJoinMode == GroupJoinMode.approval &&
          g.myRequestState == GroupMyRequestState.pending;
      final sections = ['announcements', 'members', if (manage) 'settings'];
      if (!sections.contains(tab)) tab = 'announcements';
      final generation = s.sensitive.value;
      bool current() =>
          mounted &&
          s.member &&
          s.sensitive.value == generation &&
          s.foreground.value;
      Future<void> reportGroup(
        bool appeal,
        String reason, [
        String? category,
      ]) async {
        if (!current() || s.closing) return;
        if (reason.isEmpty || reason.runes.length > 500) {
          throw const FormatException();
        }
        final body = appeal
            ? ReportGroupBody(kind: ReportGroupBodyKind.appeal, reason: reason)
            : ReportGroupBody(
                kind: ReportGroupBodyKind.report,
                reason: reason,
                category: category,
              );
        await write.run(body.toJson(), (key) async {
          await api.reportGroup(id: g.id, idempotencyKey: key, body: body);
          if (c.mounted && current()) {
            c.toast(
              appeal ? 'groups.appealSubmitted' : 'groups.reportSubmitted',
            );
          }
        });
      }

      return slivers([
        box(
          Tile(
            g.name,
            caption: _details(c, g),
            menu: moderationMenu(c, g, refresh),
            actions: [
              if (pending)
                Text(c.tr('groups.requestPending'))
              else if (published && !member && full)
                Text("${c.tr('groups.fields.memberLimit')} · ${g.memberLimit}")
              else if (published && !member && !s.closing)
                effectiveJoinMode == GroupJoinMode.inviteOnly
                    ? joinByInvite(c, refresh)
                    : Run(
                        c.tr(
                          effectiveJoinMode == GroupJoinMode.open
                              ? 'groups.joinAction'
                              : 'groups.applyJoin',
                        ),
                        () async {
                          final message = effectiveJoinMode == GroupJoinMode.open
                              ? ''
                              : await prompt(
                                  c,
                                  c.tr('groups.fields.joinMessage'),
                                );
                          if (message == null || !current()) return;
                          if (message.runes.length > 300) {
                            throw const FormatException();
                          }
                          await write.run(['join', message], (key) async {
                            final result = await api.joinGroup(
                              id: g.id,
                              idempotencyKey: key,
                              body: JoinGroupBody(message: message),
                            );
                            if (!c.mounted || !current()) return;
                            c.toast(
                              result.status == JoinGroupResultStatus.pending
                                  ? 'groups.requestSent'
                                  : 'groups.joined',
                            );
                            refresh();
                          });
                        },
                        filled: true,
                      ),
              if (member && owner && !archived && g.memberCount > 1)
                TextButton(
                  onPressed: () => setState(() => tab = 'members'),
                  child: Text(c.tr('groups.memberActions.transferOwner')),
                )
              else if (member)
                Run(c.tr('groups.leave'), () async {
                  if (!archived &&
                      (!await confirm(
                            c,
                            'groups.leave',
                            detail: g.memberCount == 1
                                ? '${g.name} · ${c.tr(published ? 'groups.archiveAction' : 'groups.states.removed')}'
                                : g.name,
                          ) ||
                          !current())) {
                    return;
                  }
                  await write.run('leave', (key) async {
                    await api.leaveGroup(id: g.id, idempotencyKey: key);
                    if (!c.mounted || !current()) return;
                    c.toast('groups.left');
                    if (c.canPop()) {
                      c.pop();
                    } else {
                      c.go(c.route('groups'));
                    }
                  });
                }),
              if (published && !s.closing)
                report(
                  c,
                  (category, reason) => reportGroup(false, reason, category),
                  label: 'groups.report',
                ),
              if (owner &&
                  !s.closing &&
                  (g.state == GroupState.hidden ||
                      g.state == GroupState.removed))
                Run(c.tr('groups.appeal'), () async {
                  final reason = await prompt(c, c.tr('groups.fields.reason'));
                  if (reason != null) {
                    await reportGroup(true, reason);
                  }
                }),
            ],
          ),
        ),
        PinnedHeaderSliver(
          child: ColoredBox(
            color: c.surface,
            child: ShPillBar(
              {
                for (final k in sections)
                  k: k == 'settings'
                      ? c.tr('nav.settings')
                      : c.tr('groups.tabs.$k'),
              },
              tab,
              (v) => setState(() => tab = v),
            ),
          ),
        ),
        if (manage && tab == 'settings') ...[
          box(
            Wrap(
              children: [
                if (_editable(g) && !s.closing)
                  Run(c.tr('groups.edit'), () async {
                    await editPanel(
                      c,
                      c.tr('groups.edit'),
                      groupForm(c, group: g),
                    );
                    if (current()) refresh();
                  }),
                if (canManage) announcement(c, g, refresh),
              ],
            ),
          ),
          box(
            ShPillBar(
              {
                'requests': c.tr('groups.tabs.requests'),
                'invites': c.tr('groups.tabs.invites'),
              },
              managementTab,
              (v) => setState(() => managementTab = v),
            ),
          ),
        ],
        if (tab == 'announcements') ...[
          Pages<GroupAnnouncement>(
            (cursor) async {
              final page = await api.listGroupAnnouncements(
                id: g.id,
                cursor: cursor,
                limit: 20,
              );
              return (items: page.items, next: page.nextCursor);
            },
            (a, reload) => Tile(
              a.title,
              caption: [
                if (a.pinned) c.tr('groups.pinned'),
                a.body,
                [
                  a.authorDisplayName.isEmpty
                      ? a.authorUsername
                      : a.authorDisplayName,
                  c.date(a.createdAt),
                ].join(' · '),
              ].join('\n'),
              actions: [
                if (a.authorUsername.isNotEmpty)
                  publicName(c, a.authorUsername),
                if (canManage)
                  Run(c.tr('groups.deleteAction'), () async {
                    if (!await confirm(c, 'groups.deleteAction') ||
                        !current()) {
                      return;
                    }
                    try {
                      await api.deleteGroupAnnouncement(
                        id: g.id,
                        announcementId: a.id,
                      );
                    } catch (e) {
                      if (statusOf(e) != 404) rethrow;
                    }
                    reload();
                  }),
              ],
            ),
            emptyKey: 'groups.emptyAnnouncements',
          ),
        ],
        if (tab == 'members')
          Pages<GroupMember>(
            (cursor) async {
              final page = await api.listGroupMembers(
                id: g.id,
                cursor: cursor,
                limit: 30,
              );
              return (items: page.items, next: page.nextCursor);
            },
            (m, _) => Tile(
              m.displayName.isNotEmpty
                  ? m.displayName
                  : m.username.isNotEmpty
                  ? m.username
                  : c.tr('common.unknown'),
              caption: c.tr('groups.roles.${m.role.value}'),
              actions: [
                if (m.username.isNotEmpty) publicName(c, m.username),
                if (canManage &&
                    m.userId != s.user?.id &&
                    m.role != GroupMemberRole.owner)
                  for (final action in [
                    if (owner) ...[
                      if (m.role == GroupMemberRole.member)
                        UpdateMemberBodyAction.setAdmin
                      else
                        UpdateMemberBodyAction.setMember,
                      UpdateMemberBodyAction.transferOwner,
                    ],
                    if (owner || m.role == GroupMemberRole.member)
                      UpdateMemberBodyAction.remove,
                  ])
                    Run(c.tr('groups.memberActions.${action.name}'), () async {
                      if (!await confirm(
                            c,
                            'groups.memberActions.${action.name}',
                          ) ||
                          !current()) {
                        return;
                      }
                      await write.run([action.value, m.userId], (key) async {
                        await api.updateGroupMember(
                          id: g.id,
                          userId: m.userId,
                          idempotencyKey: key,
                          body: UpdateMemberBody(action: action),
                        );
                        if (current()) refresh();
                      });
                    }),
              ],
            ),
          ),
        if (manage && tab == 'settings' && managementTab == 'requests') ...[
          box(
            ShPillBar(
              {
                for (final value in ListGroupJoinRequestsState.values)
                  value.value: c.tr('groups.requestStates.${value.value}'),
                '': c.tr('common.all'),
              },
              requestState,
              (v) => setState(() => requestState = v),
            ),
          ),
          Pages<GroupJoinRequest>(
            (cursor) async {
              final page = await api.listGroupJoinRequests(
                id: g.id,
                cursor: cursor,
                limit: 30,
                state: requestState.isEmpty
                    ? null
                    : ListGroupJoinRequestsState.fromJson(requestState),
              );
              return (items: page.items, next: page.nextCursor);
            },
            (r, _) => Tile(
              r.displayName.isEmpty ? r.username : r.displayName,
              caption: [
                c.tr('groups.requestStates.${r.state.value}'),
                r.message,
                c.date(r.createdAt),
              ].join('\n'),
              actions: [
                if (r.username.isNotEmpty) publicName(c, r.username),
                if (canManage && r.state == GroupJoinRequestState.pending)
                  for (final decision in DecideRequestBodyDecision.values)
                    if (!full || decision != DecideRequestBodyDecision.approve)
                      Run(c.tr('groups.${decision.value}'), () async {
                        await write.run([decision.value, r.id], (key) async {
                          await api.decideGroupJoinRequest(
                            id: g.id,
                            requestId: r.id,
                            idempotencyKey: key,
                            body: DecideRequestBody(decision: decision),
                          );
                          if (current()) refresh();
                        });
                      }),
              ],
            ),
            key: ValueKey(requestState),
            emptyKey: 'groups.emptyRequests',
          ),
        ],
        if (manage && tab == 'settings' && managementTab == 'invites')
          _Invites(
            g,
            create: canManage,
            revoke: !s.closing && (published || owner),
          ),
      ]);
    });
  }
}

class _Invites extends StatefulWidget {
  const _Invites(this.group, {required this.create, required this.revoke});
  final Group group;
  final bool create, revoke;
  @override
  State<_Invites> createState() => _InvitesState();
}

class _InvitesState extends State<_Invites> {
  var uses = '20', days = '7', revision = 0;
  final write = CommunityWrite();
  GroupInvite? fresh;
  late final session = context.session;
  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(clear);
  }

  void clear() {
    if (fresh != null) setState(() => fresh = null);
  }

  @override
  void dispose() {
    session.sensitive.removeListener(clear);
    fresh = null;
    super.dispose();
  }

  @override
  Widget build(BuildContext c) {
    final id = widget.group.id, api = session.api;
    final generation = session.sensitive.value;
    bool current() =>
        mounted &&
        session.foreground.value &&
        generation == session.sensitive.value &&
        ModalRoute.isCurrentOf(c) != false;
    return slivers([
      if (widget.create)
        box(
          StackList([
            Input(
              '${c.tr('groups.fields.maxUses')} · \u20661–500\u2069',
              (v) => uses = v,
              initial: uses,
            ),
            Input(
              '${c.tr('groups.fields.expiresDays')} · \u20661–30\u2069',
              (v) => days = v,
              initial: days,
            ),
            Run(c.tr('groups.createInvite'), () async {
              final body = CreateInviteBody(
                maxUses: numberIn(uses, 1, 500),
                expiresDays: numberIn(days, 1, 30),
              );
              clear();
              await write.run(body.toJson(), (key) async {
                final invite = await api.createGroupInvite(
                  id: id,
                  idempotencyKey: key,
                  body: body,
                );
                if (!c.mounted || !current()) return;
                setState(() {
                  fresh = invite;
                  revision++;
                });
                if (invite.code != null) c.toast('groups.inviteCreated');
              });
            }),
            if (fresh?.code case final code?) ...[
              SelectableText(code),
              Run(c.tr('groups.copyCode'), () async {
                if (!current() || fresh?.code != code) return;
                try {
                  await Clipboard.setData(ClipboardData(text: code));
                } catch (_) {
                  if (c.mounted && current()) c.toast('groups.copyFailed');
                  return;
                }
                if (c.mounted && current()) c.toast('groups.copied');
              }),
            ],
          ]),
        ),
      Pages<GroupInvite>(
        (cursor) async {
          final page = await api.listGroupInvites(
            id: id,
            cursor: cursor,
            limit: 30,
          );
          return (items: page.items, next: page.nextCursor);
        },
        (invite, reload) => Tile(
          '${invite.codePrefix}…',
          caption: [
            '\u2066${invite.usedCount} / ${invite.maxUses}\u2069',
            c.date(invite.expiresAt),
            if (invite.revokedAt != null) c.tr('groups.revoked'),
          ].join(' · '),
          actions: [
            if (widget.revoke && invite.revokedAt == null)
              Run(c.tr('groups.revoke'), () async {
                if (!await confirm(c, 'groups.revoke') || !current()) return;
                try {
                  await api.revokeGroupInvite(id: id, inviteId: invite.id);
                } catch (e) {
                  if (statusOf(e) != 404) rethrow;
                }
                if (!mounted) return;
                if (invite.id == fresh?.id) clear();
                reload();
              }),
          ],
        ),
        key: ValueKey(revision),
        emptyKey: 'groups.emptyInvites',
      ),
    ]);
  }
}

Widget announcement(BuildContext c, Group g, VoidCallback refresh) =>
    _GroupWrite(
      (_, _, write) => Run(c.tr('groups.newAnnouncement'), () async {
        var title = '', body = '', pin = false;
        final s = c.session, generation = s.sensitive.value;
        await editPanel(
          c,
          c.tr('groups.newAnnouncement'),
          StatefulBuilder(
            builder: (context, set) => StackList([
              Input(c.tr('groups.fields.announcementTitle'), (v) => title = v),
              Input(
                c.tr('groups.fields.announcementBody'),
                (v) => body = v,
                multiline: true,
              ),
              SwitchListTile(
                value: pin,
                onChanged: (v) => set(() => pin = v),
                title: Text(c.tr('groups.pinAnnouncement')),
              ),
              Run(c.tr('groups.publishAnnouncement'), () async {
                if (title.trim().isEmpty ||
                    title.runes.length > 120 ||
                    body.trim().isEmpty ||
                    body.runes.length > 4000) {
                  throw const FormatException();
                }
                if (!c.mounted ||
                    generation != s.sensitive.value ||
                    s.closing) {
                  return;
                }
                final input = CreateAnnouncementBody(
                  title: title.trim(),
                  body: body.trim(),
                  pinned: pin,
                );
                await write.run(input.toJson(), (key) async {
                  await s.api.createGroupAnnouncement(
                    id: g.id,
                    idempotencyKey: key,
                    body: input,
                  );
                  if (!context.mounted ||
                      !c.mounted ||
                      s.sensitive.value != generation) {
                    return;
                  }
                  context.pop();
                  c.toast('groups.announcementCreated');
                  refresh();
                });
              }, filled: true),
            ]),
          ),
        );
      }),
      key: ValueKey(g.id),
    );
