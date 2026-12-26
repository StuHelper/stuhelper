import 'dart:async';
import 'dart:typed_data';

import '../../core/ui.dart';
import '../../platform/memory_preview.dart';
import 'report.dart';
import 'rules.dart';

Widget? moderationMenu(BuildContext c, Object model, VoidCallback reload) {
  final target = targetOf(model), user = c.session.user;
  if (!target.direct(user) && !target.decide(user) && !target.canReveal(user)) {
    return null;
  }
  return IconButton(
    tooltip: c.tr('quick.title'),
    icon: const Icon(Icons.more_horiz),
    onPressed: () async {
      await showModalBottomSheet<void>(
        context: c,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (_) => QuickModerationSheet(target: target),
      );
      if (c.mounted) reload();
    },
  );
}

class QuickModerationSheet extends StatelessWidget {
  const QuickModerationSheet({super.key, required this.target});
  final CardTarget target;
  @override
  Widget build(BuildContext context) => FractionallySizedBox(
    heightFactor: .92,
    child: ModerationTriageScreen(target: target),
  );
}

class ModerationTriageScreen extends StatefulWidget {
  const ModerationTriageScreen({super.key, this.target});
  final CardTarget? target;
  @override
  State<ModerationTriageScreen> createState() => _TriageState();
}

typedef QueueScope = ({
  String school,
  String campus,
  String module,
  String groupId,
});

class _TriageState extends State<ModerationTriageScreen> {
  late final s = context.session;
  CardTarget? get target => widget.target;
  final rows = <Task>[];
  List<KindSpec> kinds = [];
  TaskDetail? task;
  KindSpec? spec;
  String? after, error, revealed;
  String reason = '', action = '', query = '';
  ViolationCategory? category;
  bool direct = false, loading = false, locked = false;
  int index = 0, version = 0;
  ({Uint8List bytes, String mime})? attachment;
  late QueueScope scope;

  Set<QueueScope> get scopes {
    final user = s.user;
    final grants = user?.grants.where(queueGrant) ?? <Grant>[];
    String specific(String v) => v == '*' ? '' : v;
    return {
      if (user?.isSuperAdmin == true)
        (school: s.http.school, campus: '', module: '', groupId: ''),
      for (final g in grants.where(
        (g) => g.school == '*' || g.school == s.http.school,
      ))
        (
          school: s.http.school,
          campus: specific(g.campus),
          module: specific(g.module),
          groupId: specific(g.groupId),
        ),
      for (final g in grants)
        (
          school: specific(g.school),
          campus: specific(g.campus),
          module: specific(g.module),
          groupId: specific(g.groupId),
        ),
      if (user?.isSuperAdmin == true)
        (school: '', campus: '', module: '', groupId: ''),
    };
  }

  @override
  void initState() {
    super.initState();
    s.sensitive.addListener(clear);
    scope = target == null
        ? scopes.firstOrNull ??
              (school: '', campus: '', module: '', groupId: '')
        : (
            school: target!.scope.school,
            campus: target!.scope.campus,
            module: target!.scope.module,
            groupId: '',
          );
    direct =
        target != null &&
        (target!.direct(s.user) ||
            target!.canReveal(s.user) && !target!.decide(s.user));
    unawaited(load());
  }

  void reset() {
    version++;
    s.http.closePreviews();
    task = null;
    spec = null;
    revealed = null;
    attachment = null;
    category = null;
    action = '';
    reason = '';
    error = null;
  }

  void clear() {
    if (!mounted) return;
    setState(() {
      reset();
      rows.clear();
      kinds = [];
      after = null;
      locked = true;
      loading = false;
    });
  }

  @override
  void dispose() {
    s.sensitive.removeListener(clear);
    reset();
    rows.clear();
    unawaited(s.files.clear());
    super.dispose();
  }

  bool current(int v) => mounted && version == v;
  String? filter(String value) => value.isEmpty ? null : value;

  Future<void> load({int? position}) async {
    if (loading) return;
    setState(() {
      reset();
      loading = true;
      locked = false;
    });
    final v = version;
    try {
      if (target == null && !scopes.contains(scope) && scopes.isNotEmpty) {
        scope = scopes.first;
      }
      if (direct) {
        if (target == null ||
            !(target!.direct(s.user) || target!.canReveal(s.user))) {
          error = 'error.forbidden';
        }
        return;
      }
      if (target != null && !target!.decide(s.user) ||
          target == null &&
              !(s.user?.isSuperAdmin == true ||
                  s.user?.grants.any(queueGrant) == true)) {
        error = 'error.forbidden';
        return;
      }
      if (position == null) {
        rows.clear();
        after = null;
        final summary = await s.api.moderationSummary(
          school: filter(scope.school),
          campus: filter(scope.campus),
          module: filter(scope.module),
          groupId: filter(scope.groupId),
        );
        if (!mounted || !current(v)) return;
        kinds = summary.kinds;
      }
      if (position == null || position >= rows.length && after != null) {
        final page = await s.api.listModerationTasks(
          school: filter(scope.school),
          campus: filter(scope.campus),
          module: filter(scope.module),
          groupId: filter(scope.groupId),
          targetId: target?.id,
          state: ListModerationTasksState.waiting,
          afterId: after,
          q: filter(query),
        );
        if (!mounted || !current(v)) return;
        rows.addAll(page.items);
        after = page.nextId;
      }
      if (rows.isEmpty) return;
      index = (position ?? 0).clamp(0, rows.length - 1);
      final data = await s.api.getModerationTask(id: rows[index].id);
      if (!mounted || !current(v)) return;
      final scopeOfTask = (
        school: data.school,
        campus: data.campus,
        module: data.module,
      );
      final kind = kinds
          .where((k) => k.module == data.module && k.kind == data.contentKind)
          .firstOrNull;
      if (data.state != TaskDetailState.waiting) {
        error = 'error.conflict';
        return;
      }
      if (kind == null ||
          !allows(
            s.user,
            'moderation.decide',
            scopeOfTask,
            groupId: data.groupId,
          ) ||
          (target != null &&
              (target!.id != data.targetId ||
                  target!.scope.school != data.school ||
                  target!.scope.campus != data.campus ||
                  target!.scope.module != data.module))) {
        error = 'error.forbidden';
        return;
      }
      task = data;
      spec = kind;
    } catch (e) {
      if (current(v)) error = problemKey(e);
    } finally {
      if (current(v)) setState(() => loading = false);
    }
  }

  String? get reveal {
    if (direct) return target!.canReveal(s.user) ? target!.reveal : null;
    final data = task;
    if (data == null) return null;
    final permission = '${data.module}.author.read';
    if (data.preview.authorRevealPermission != permission ||
        !allows(s.user, permission, (
          school: data.school,
          campus: data.campus,
          module: data.module,
        ), groupId: data.groupId)) {
      return null;
    }
    for (final path in ['reviews', 'community/posts', 'community/comments']) {
      if (path.split('/').first == data.module &&
          data.preview.authorRevealPath ==
              '/api/v1/admin/$path/${data.targetId}/author-reveal') {
        return path;
      }
    }
    return null;
  }

  Future<void> showAuthor() async {
    final v = version;
    if (!await confirm(context, 'quick.audit') ||
        !current(v) ||
        reveal == null) {
      return;
    }
    final id = task?.targetId ?? target!.id;
    final body = ReasonInput(reason: filter(reason.trim()));
    final path = reveal;
    String author;
    if (path == 'reviews') {
      final a = await s.api.revealReviewAuthor(id: id, body: body);
      author = '${a.displayName} @${a.username}';
    } else {
      final a = path == 'community/posts'
          ? await s.api.revealCommunityPostAuthor(id: id, body: body)
          : await s.api.revealCommunityCommentAuthor(id: id, body: body);
      author = '${a.displayName} @${a.username}';
    }
    if (current(v)) setState(() => revealed = author);
  }

  Future<void> preview(Attachment file) async {
    final v = version;
    final bytes = await s.http.preview(file.previewUrl!, file.mimeType);
    if (current(v)) {
      setState(() => attachment = (bytes: bytes, mime: file.mimeType));
    }
  }

  String get module => task?.module ?? scope.module;
  List<String> get actions => direct
      ? (target!.direct(s.user) ? target!.actions : [])
      : spec?.actions ?? [];
  bool get destructive => needsCategory(action, spec, module);
  bool get valid => validDecision(
    user: s.user,
    actions: actions,
    action: action,
    module: module,
    reason: reason,
    kind: spec,
    category: category,
  );

  Future<void> send() async {
    if (!valid || loading) return;
    final v = version;
    if (!await confirm(context, 'quick.$action') || !current(v) || !valid) {
      return;
    }
    setState(() => loading = true);
    final id = task?.id ?? target!.id, rev = task?.revision ?? target!.revision;
    final text = filter(reason.trim()),
        code = destructive ? category?.value : null;
    final key = nonce();
    try {
      if (direct && module == 'community') {
        final body = CommunityModeration(
          action: CommunityModerationAction.fromJson(action),
          expectedRevision: rev,
          reason: text,
        );
        if (target!.extra.isEmpty) {
          await s.api.moderateCommunityComment(
            id: id,
            idempotencyKey: key,
            body: body,
          );
        } else {
          await s.api.moderateCommunityPost(
            id: id,
            idempotencyKey: key,
            body: body,
          );
        }
      } else if (direct && module == 'groups') {
        await s.api.moderateGroup(
          id: id,
          idempotencyKey: key,
          body: AdminModerateBody(
            action: AdminModerateBodyAction.fromJson(action),
            expectedRevision: rev,
            category: code,
            reason: text,
          ),
        );
      } else {
        final body = DecideInputBody(
          action: DecideInputBodyAction.fromJson(action),
          expectedRevision: rev,
          category: code,
          reason: text,
        );
        if (!direct) {
          await s.api.decideModerationTask(
            id: id,
            idempotencyKey: key,
            body: body,
          );
        } else if (module == 'reviews') {
          await s.api.moderateReview(id: id, idempotencyKey: key, body: body);
        } else {
          await s.api.moderateResource(id: id, idempotencyKey: key, body: body);
        }
      }
      if (!mounted || !current(v)) return;
      context.toast('quick.saved');
    } catch (e) {
      if (!mounted || !current(v)) return;
      if (statusOf(e) != 409) rethrow;
      context.toast('error.conflict');
      if (!direct) {
        loading = false;
        return load();
      }
    } finally {
      if (current(v)) setState(() => loading = false);
    }
    if (!mounted) return;
    if (target != null) {
      Navigator.of(context).pop();
    } else {
      await load();
    }
  }

  void select(String value) => setState(() {
    action = value;
    category = null;
  });
  @override
  Widget build(BuildContext context) {
    final c = context, data = task, kind = spec;
    final positive = kind?.quickApprove ?? '',
        negative = kind == null
            ? ''
            : (kind.quickReject.isEmpty ? kind.quickHide : kind.quickReject);
    final canNext = index + 1 < rows.length || after != null;
    final canAct =
        !locked && !loading && error == null && (direct || data != null);
    return Scaffold(
      appBar: AppBar(
        title: Text(
          c.tr(target == null ? 'capability.moderation' : 'quick.title'),
        ),
        actions: [
          IconButton(
            onPressed: loading ? null : load,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: ListView(
        padding: const EdgeInsetsDirectional.all(16),
        children: [
          if (target != null)
            Wrap(
              children: [
                if (target!.direct(s.user) || target!.canReveal(s.user))
                  TextButton(
                    onPressed: loading
                        ? null
                        : () {
                            direct = true;
                            load();
                          },
                    child: Text(c.tr('quick.direct')),
                  ),
                if (target!.decide(s.user))
                  TextButton(
                    onPressed: loading
                        ? null
                        : () {
                            direct = false;
                            load();
                          },
                    child: Text(c.tr('quick.task')),
                  ),
              ],
            )
          else ...[
            if (scopes.length > 1)
              Choice(
                c.tr('quick.triage'),
                scope,
                {
                  for (final option in scopes)
                    option: [
                      if (option.school.isNotEmpty) option.school,
                      if (option.campus.isNotEmpty) option.campus,
                      option.module.isEmpty
                          ? c.tr('common.all')
                          : moderationModuleLabel(c, option.module),
                      if (option.groupId.isNotEmpty) option.groupId,
                    ].join(' · '),
                },
                (value) {
                  if (loading) return;
                  scope = value;
                  load();
                },
              ),
            Input(
              c.tr('common.search'),
              (v) => query = v,
              submit: (_) => load(),
            ),
          ],
          if (loading)
            const LinearProgressIndicator()
          else if (locked || error != null) ...[
            if (error != null) Text(c.tr(error!)),
            Run(c.tr('common.retry'), load),
          ] else if (!direct && data == null)
            Text(c.tr('quick.none')),
          if (canAct)
            StackList(key: ValueKey(version), [
              if (data != null) ...[
                Dismissible(
                  key: ValueKey(data.id),
                  dismissThresholds: const {
                    DismissDirection.startToEnd: .7,
                    DismissDirection.endToStart: .7,
                  },
                  confirmDismiss: (direction) async {
                    final intent = direction == DismissDirection.startToEnd
                        ? positive
                        : negative;
                    if (actions.contains(intent)) select(intent);
                    return false;
                  },
                  child: Tile(
                    data.preview.title,
                    caption: [
                      data.ticketNo,
                      if (data.module == 'wiki')
                        c.tr('wiki.${data.contentKind}'),
                      if (data.module == 'wiki') data.groupId,
                      data.reason,
                      data.preview.body,
                      if (data.preview.originalBody != null)
                        '− ${data.preview.originalBody}',
                      if (data.preview.proposedBody != null)
                        '+ ${data.preview.proposedBody}',
                      for (final f in data.preview.fields ?? <Field2>[])
                        '${f.key} · ${f.value}',
                    ].join('\n'),
                  ),
                ),
                for (final a in data.preview.attachments ?? <Attachment>[])
                  Run(
                    a.filename,
                    a.previewUrl != null &&
                            a.sizeBytes <= previewLimit &&
                            isPreviewableMime(a.mimeType)
                        ? () => preview(a)
                        : null,
                  ),
                if (attachment case final file?)
                  MemoryPreview(
                    file.bytes,
                    file.mime,
                    key: ObjectKey(file.bytes),
                  ),
              ],
              Wrap(
                spacing: 6,
                children: [
                  for (final item in actions)
                    ChoiceChip(
                      label: Text(c.tr('quick.$item')),
                      selected: item == action,
                      onSelected: (_) => select(item),
                    ),
                ],
              ),
              if (destructive)
                violations(c, category, (v) => setState(() => category = v)),
              Input(
                c.tr('quick.reason'),
                (v) => setState(() => reason = v),
                multiline: true,
              ),
              if (reveal != null)
                Run(
                  c.tr('quick.reveal'),
                  s.user?.isSuperAdmin == true || reason.trim().isNotEmpty
                      ? showAuthor
                      : null,
                ),
              if (revealed != null) Text(revealed!),
            ]),
        ],
      ),
      bottomNavigationBar: !canAct || direct && actions.isEmpty
          ? null
          : SafeArea(
              child: Wrap(
                alignment: WrapAlignment.center,
                children: [
                  if (!direct) ...[
                    TextButton(
                      onPressed: index > 0
                          ? () => load(position: index - 1)
                          : null,
                      child: Text(c.tr('mp.previous')),
                    ),
                    TextButton(
                      onPressed: canNext
                          ? () => load(position: index + 1)
                          : null,
                      child: Text(c.tr('mp.skip')),
                    ),
                    if (actions.contains(positive))
                      TextButton(
                        onPressed: () => select(positive),
                        child: Text(c.tr('quick.approve')),
                      ),
                    if (actions.contains(negative))
                      TextButton(
                        onPressed: () => select(negative),
                        child: Text(c.tr('quick.$negative')),
                      ),
                  ],
                  Run(
                    c.tr('common.confirm'),
                    valid ? send : null,
                    filled: true,
                  ),
                ],
              ),
            ),
    );
  }
}

String moderationModuleLabel(BuildContext c, String module) {
  final keys = {
    'reviews': 'quick.modules.reviews',
    'community': 'quick.modules.community',
    'resources': 'quick.modules.resources',
    'groups': 'quick.modules.groups',
    'profiles': 'quick.modules.profiles',
    'teacher_homepage': 'quick.modules.teacher_homepage',
    for (final extension in c.extensions) ...extension.moderationModuleKeys,
  };
  return c.tr(keys[module] ?? 'capability.moderation');
}
