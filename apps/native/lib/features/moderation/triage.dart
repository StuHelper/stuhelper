import 'dart:async';
import 'dart:typed_data';

import '../../core/ui.dart';
import '../../platform/memory_preview.dart';
import '../wiki/wiki.dart' show WikiChanges;
import 'report.dart';
import 'rules.dart';

Widget? moderationMenu(BuildContext c, Object model, VoidCallback reload) {
  if (!c.session.member || !c.session.capabilities.contains('moderation')) {
    return null;
  }
  final board = model is WikiPage ? 'wiki.${model.section.id}' : '';
  final target = targetOf(model), user = c.session.user;
  if (!target.direct(user) &&
      !target.decide(user, board: board) &&
      !target.canReveal(user)) {
    return null;
  }
  return IconButton(
    tooltip: c.tr('quick.title'),
    icon: const ShIcon(ShIconName.ellipsis),
    onPressed: () async {
      await showModalBottomSheet<void>(
        context: c,
        useRootNavigator: true,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (_) => QuickModerationSheet(target: target, board: board),
      );
      if (c.mounted) reload();
    },
  );
}

class QuickModerationSheet extends StatelessWidget {
  const QuickModerationSheet({
    super.key,
    required this.target,
    this.board = '',
  });
  final String board;
  final CardTarget target;
  @override
  Widget build(BuildContext context) => FractionallySizedBox(
    heightFactor: .92,
    child: ModerationTriageScreen(target: target, board: board),
  );
}

class ModerationTriageScreen extends StatefulWidget {
  const ModerationTriageScreen({super.key, this.target, this.board = ''});
  final String board;
  final CardTarget? target;
  @override
  State<ModerationTriageScreen> createState() => _TriageState();
}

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
  bool direct = false, loading = false, locked = false, scopedQueue = false;
  bool get canDecide => target?.decide(s.user, board: widget.board) == true;
  bool get available =>
      s.member && s.foreground.value && s.capabilities.contains('moderation');
  int index = 0, version = 0;
  ({Uint8List bytes, String mime, ReadScope scope})? attachment;
  PreviewCancellation? _previewCancel;
  late QueueScope scope;
  final sections = <String, Map<String, ModerationSection>>{};

  Future<void> loadSections(String school, int v) async {
    if (school.isEmpty || sections.containsKey(school)) return;
    try {
      final result = await s.api.listWikiModerationSections(school: school);
      if (current(v)) {
        setState(
          () => sections[school] = {
            for (final item in result.items) 'wiki.${item.id}': item,
          },
        );
      }
    } on Exception {
      // A missing label must not prevent review of an authorized task.
    }
  }

  String boardName(ModerationSection? item) {
    for (final name in [
      item?.names[s.http.locale],
      item?.names['zh-CN'],
      item?.slug,
    ]) {
      if (name != null && name.isNotEmpty) return name;
    }
    return context.tr('wiki.section');
  }

  Set<QueueScope> get scopes => moderationScopes(s.user, s.http.school);

  @override
  void initState() {
    super.initState();
    s.sensitive.addListener(clear);
    s.cacheChanges.addListener(clearAttachment);
    s.locale.addListener(clearAttachment);
    scope = target == null
        ? scopes.firstOrNull ??
              (school: '', campus: '', module: '', groupId: '')
        : (
            school: target!.scope.school,
            campus: target!.scope.campus,
            module: target!.scope.module,
            groupId: widget.board,
          );
    direct =
        target != null &&
        (target!.direct(s.user) || target!.canReveal(s.user) && !canDecide);
    unawaited(load());
  }

  void clearAttachment() {
    _previewCancel?.cancel();
    _previewCancel = null;
    if (mounted) setState(() => attachment = null);
  }

  void reset() {
    _previewCancel?.cancel();
    _previewCancel = null;
    version++;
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
      sections.clear();
      after = null;
      locked = true;
      loading = false;
    });
  }

  @override
  void dispose() {
    s.sensitive.removeListener(clear);
    s.cacheChanges.removeListener(clearAttachment);
    s.locale.removeListener(clearAttachment);
    reset();
    rows.clear();
    unawaited(s.files.clear());
    super.dispose();
  }

  bool current(int v) => mounted && version == v && available;
  String? filter(String value) => value.isEmpty ? null : value;

  Future<void> load({int? position}) async {
    if (loading || !available) return;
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
      if (target != null && !canDecide ||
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
        if (target == null && scopes.length > 1) {
          final schools = {
            for (final option in scopes)
              if (option.groupId.isNotEmpty) option.school,
          };
          for (final school in schools) {
            unawaited(loadSections(school, v));
          }
        }
      }
      if (position == null || position >= rows.length && after != null) {
        final page = await s.api.listModerationTasks(
          school: filter(scope.school),
          campus: filter(scope.campus),
          module: filter(scope.module),
          groupId: filter(scope.groupId),
          targetId: scopedQueue ? null : target?.id,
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
      final row = rows[index];
      final data = await s.api.getModerationTask(id: row.id);
      if (!mounted || !current(v)) return;
      final scopeOfTask = (
        school: data.school,
        campus: data.campus,
        module: data.module,
      );
      final kind = kinds
          .where((k) => k.module == data.module && k.kind == data.contentKind)
          .firstOrNull;
      if (data.state != TaskDetailState.waiting ||
          data.id != row.id ||
          data.revision != row.revision ||
          data.contentKind != row.contentKind) {
        error = 'error.conflict';
        return;
      }
      if (kind == null ||
          (scope.groupId.isNotEmpty && scope.groupId != data.groupId) ||
          !allows(
            s.user,
            'moderation.decide',
            scopeOfTask,
            groupId: data.groupId,
          ) ||
          (target != null &&
              ((!scopedQueue && target!.id != data.targetId) ||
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
        !validReason(s.user, reason) ||
        revealed != null ||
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
    clearAttachment();
    final request = _previewCancel = PreviewCancellation();
    final captured = s.captureRead(scope.school, file.previewUrl!, v);
    final bytes = await s.http.preview(
      file.previewUrl!,
      file.mimeType,
      cancellation: request,
    );
    if (current(v) && request.active && s.accepts(captured)) {
      setState(
        () => attachment = (bytes: bytes, mime: file.mimeType, scope: captured),
      );
    }
  }

  String get module => task?.module ?? scope.module;
  List<String> get actions => direct
      ? (target!.direct(s.user) ? target!.actions : [])
      : spec?.actions ?? [];
  bool get destructive => needsCategory(action, spec, module);
  bool get authorized {
    if (!available || locked || loading) return false;
    if (direct) return target?.direct(s.user) == true;
    final item = task;
    return item != null &&
        allows(s.user, 'moderation.decide', (
          school: item.school,
          campus: item.campus,
          module: item.module,
        ), groupId: item.groupId) &&
        (target == null || canDecide);
  }

  bool get valid =>
      authorized &&
      validDecision(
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
            body: CommentModeration(
              action: CommentModerationAction.fromJson(action),
              expectedRevision: rev,
              reason: text,
            ),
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
          await s.api.moderateResource(
            id: id,
            idempotencyKey: key,
            body: ResourceModeration(
              action: ResourceModerationAction.fromJson(action),
              expectedRevision: rev,
              category: code,
              reason: text,
            ),
          );
        }
      }
      if (!mounted || !current(v)) return;
      context.toast('quick.saved');
    } catch (e) {
      if (!mounted || !current(v)) return;
      if (statusOf(e) != 409) {
        context.toast(problemKey(e));
        return;
      }
      context.toast('error.conflict');
      if (!direct) {
        loading = false;
        return load();
      }
    } finally {
      if (current(v)) setState(() => loading = false);
    }
    if (!mounted) return;
    if (target != null && !scopedQueue) {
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
        available &&
        !locked &&
        !loading &&
        error == null &&
        (direct || data != null);
    return Scaffold(
      appBar: AppBar(
        title: Text(c.tr(target == null ? 'me.workbench' : 'quick.title')),
        actions: [
          IconButton(
            tooltip: c.tr('common.refresh'),
            onPressed: loading ? null : load,
            icon: const ShIcon(ShIconName.refreshCw),
          ),
        ],
      ),
      body: ListView(
        padding: const EdgeInsetsDirectional.all(ShSharedTokens.spacePage),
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
                            scopedQueue = false;
                            load();
                          },
                    child: Text(c.tr('quick.direct')),
                  ),
                if (canDecide)
                  TextButton(
                    onPressed: loading
                        ? null
                        : () {
                            direct = false;
                            scopedQueue = false;
                            load();
                          },
                    child: Text(c.tr('quick.task')),
                  ),
                if (canDecide)
                  TextButton(
                    onPressed: loading
                        ? null
                        : () {
                            direct = false;
                            scopedQueue = true;
                            load();
                          },
                    child: Text(c.tr('quick.triage')),
                  ),
              ],
            )
          else ...[
            if (scopes.length > 1)
              Choice(
                c.tr('quick.scope'),
                scope,
                {
                  for (final option in scopes)
                    option: [
                      if (option.school.isNotEmpty) option.school,
                      if (option.campus.isNotEmpty) option.campus,
                      option.module.isEmpty
                          ? c.tr('common.all')
                          : moderationModuleLabel(c, option.module),
                      if (option.groupId.isNotEmpty)
                        boardName(sections[option.school]?[option.groupId]),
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
                if (target != null && !scopedQueue && rows.length > 1)
                  Choice<int>(c.tr('quick.task'), index, {
                    for (final entry in rows.indexed)
                      entry.$1: entry.$2.ticketNo,
                  }, (value) => load(position: value)),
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
                  child: _caseCard(c, data, boardName(data.preview.section)),
                ),
                if (data.module == 'wiki' && data.contentKind == 'wiki_submit')
                  SizedBox(
                    height: MediaQuery.sizeOf(c).height * .46,
                    child: CustomScrollView(
                      primary: false,
                      slivers: [
                        WikiChanges(
                          data.preview.originalBody ?? '',
                          data.preview.proposedBody ?? '',
                        ),
                      ],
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
                    scope: file.scope,
                    key: ObjectKey(file.bytes),
                  ),
              ],
              if (actions.isNotEmpty)
                Text(
                  c.tr('quick.action'),
                  style: Theme.of(c).textTheme.titleMedium,
                ),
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
              if (destructive) ...[
                violations(c, category, (v) => setState(() => category = v)),
                if (category == null)
                  Text(c.tr('violation.required'))
                else
                  TextButton(
                    onPressed: () => setState(() => category = null),
                    child: Text(c.tr('quick.clearCategory')),
                  ),
              ],
              TextFormField(
                initialValue: reason,
                onChanged: (v) => setState(() => reason = v),
                minLines: 3,
                maxLines: 8,
                maxLength: 500,
                decoration: InputDecoration(
                  floatingLabelBehavior: FloatingLabelBehavior.auto,
                  labelText: c.tr('quick.reason'),
                  border: const OutlineInputBorder(),
                ),
              ),
              if (reveal != null && revealed == null)
                Run(
                  c.tr('quick.reveal'),
                  validReason(s.user, reason) ? showAuthor : null,
                ),
              if (revealed != null) Text(revealed!),
            ]),
        ],
      ),
      bottomNavigationBar: !canAct || direct && actions.isEmpty
          ? null
          : SafeArea(
              minimum: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(c).bottom,
              ),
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
                        child: Text(c.tr('quick.$positive')),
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
    'wiki': 'quick.modules.wiki',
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

String _categoryLabel(BuildContext c, String code) =>
    ViolationCategory.values.any((category) => category.value == code)
    ? c.tr('violation.categories.$code.name')
    : code;

String _fieldText(BuildContext c, String module, Field2 field) {
  final key = '$module.${field.key}', value = field.value;
  final labelKey = switch (key) {
    'community.tags' => 'resources.tags',
    'community.time_hint' => 'community.time',
    'community.contact_hint' => 'community.contact',
    'community.location' ||
    'resources.origin' ||
    'resources.source' ||
    'resources.author' ||
    'resources.license' ||
    'resources.tags' => key,
    'resources.course' => 'academic.course',
    'profiles.username' => 'auth.username',
    'teacher_homepage.request_kind' => 'teacherHomepage.requestKind',
    'teacher_homepage.reason' => 'teacherHomepage.reason',
    'teacher_homepage.category' => 'quick.originalCategory',
    _ => 'quick.fields.$key',
  };
  // Free text is evidence. Only translate a member of the field's own enum.
  final text = switch (key) {
    'groups.kind' when GroupKind.values.any((kind) => kind.value == value) =>
      c.tr('groups.kinds.$value'),
    'groups.join_mode'
        when GroupJoinMode.values.any((mode) => mode.value == value) =>
      c.tr('groups.joinModes.$value'),
    'groups.visibility'
        when value == 'campus' ||
            GroupVisibility.values.any((v) => v.value == value) =>
      c.tr('groups.visibilities.$value'),
    'resources.origin'
        when const {'original', 'known', 'unknown'}.contains(value) =>
      c.tr('resources.$value'),
    'teacher_homepage.request_kind'
        when TeacherHomepageRequestPayloadKind.values.any(
          (k) => k.value == value,
        ) =>
      c.tr('teacherHomepage.kinds.$value'),
    'teacher_homepage.page_visibility'
        when TeacherHomepageControlsStatePageVisibility.values.any(
          (v) => v.value == value,
        ) =>
      c.tr('quick.values.teacher_homepage.page_visibility.$value'),
    'teacher_homepage.category' => _categoryLabel(c, value),
    _ => value,
  };
  final label = c.tr(labelKey);
  return '${label == labelKey ? field.key : label} · $text';
}

Widget _caseCard(BuildContext c, TaskDetail data, String board) {
  final preview = data.preview;
  final scope = [
    data.school,
    data.campus,
    if (data.module == 'wiki') board,
  ].where((s) => s.isNotEmpty).join(' · ');
  final kindKey = 'quick.taskKind.${data.contentKind}';
  final kind = c.tr(kindKey);
  return Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Tile(
        '${kind == kindKey ? data.contentKind : kind} · ${moderationModuleLabel(c, data.module)}',
        caption: [
          if (scope.isNotEmpty) '${c.tr('quick.scope')} · $scope',
          '${c.tr('quick.ticketNo')} · \u2066${data.ticketNo}\u2069',
          if (preview.shortCode.isNotEmpty)
            '${c.tr('quick.targetCode')} · \u2066${preview.shortCode}\u2069',
          if (data.category.isNotEmpty)
            '${c.tr('quick.originalCategory')} · ${_categoryLabel(c, data.category)}',
          if (data.reason.isNotEmpty)
            '${c.tr('academic.review.reason')} · ${data.reason}',
        ].join('\n'),
      ),
      for (final message in data.messages ?? const <ModerationAppealMessage>[])
        Tile(
          c.tr('feedback.categories.appeal'),
          caption: '${c.date(message.createdAt)}\n${message.body}',
        ),
      Tile(
        preview.title,
        caption: [
          if (preview.body.isNotEmpty) preview.body,
          if (data.contentKind != 'wiki_submit' && preview.originalBody != null)
            '− ${preview.originalBody}',
          if (data.contentKind != 'wiki_submit' && preview.proposedBody != null)
            '+ ${preview.proposedBody}',
          for (final field in preview.fields ?? <Field2>[])
            _fieldText(c, data.module, field),
        ].join('\n'),
      ),
    ],
  );
}
