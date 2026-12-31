part of 'wiki.dart';

Widget wikiEditor(BuildContext c) {
  final school = c.school, code = c.param('code'), proposal = c.param('id');
  if (!wikiSchool.hasMatch(school) ||
      code.isNotEmpty && !wikiCode.hasMatch(code) ||
      proposal.isNotEmpty && (code.isEmpty || !wikiId.hasMatch(proposal))) {
    return box(Text(c.tr('wiki.unavailable')));
  }
  return _wikiContent(
    (op) => c.session.api.getMyWikiWorkspace(
      extra: NoStoreReceipt().extra,
      school: school,
      cancelToken: op.cancelToken,
    ),
    (work, reload) => _Editor(
      school,
      code,
      proposal,
      work,
      reload,
      key: ValueKey(c.session.closing),
    ),
    key: ValueKey((school, code, proposal)),
  );
}

class _Editor extends StatefulWidget {
  const _Editor(
    this.school,
    this.code,
    this.proposal,
    this.work,
    this.reload, {
    super.key,
  });
  final String school, code, proposal;
  final WikiWorkspace work;
  final VoidCallback reload;
  @override
  State<_Editor> createState() => _EditorState();
}

class _EditorState extends State<_Editor> {
  late final session = context.session;
  late ReadScope scope = session.captureRead(school, widget.code, 'edit');
  late final api = session.api;
  late String code = widget.code;
  String get school => widget.school;
  final title = TextEditingController(),
      slug = TextEditingController(),
      markdown = TextEditingController(),
      summary = TextEditingController();
  final uploads = <String, Uint8List>{};
  final action = PreviewCancellation();
  WikiTree? tree;
  List<Campus> campuses = const [];
  String section = '', campus = '';
  WikiEntry? parent;
  WikiEditContext? edit;
  WikiDraft? draft;
  bool busy = false,
      review = false,
      conflict = false,
      stale = false,
      dirty = false,
      finished = false;
  bool refreshingConflict = false;
  int proposalVersion = 0, editorVersion = 0, bodyVersion = 0;
  String? error, replayKey;
  Future<void> Function()? retryWrite;
  PreviewCancellation? upload;
  double? progress;

  bool get active =>
      mounted &&
      !finished &&
      session.member &&
      session.accepts(scope) &&
      session.capabilities.contains('wiki');
  void check() {
    if (!active) throw StateError('Expired Wiki editor');
  }

  Iterable<WikiWork> get mine =>
      widget.work.items.where((v) => v.shortCode == code);
  ({String id, int revision})? get deleteTarget {
    if (draft case final value?) {
      return (id: value.id, revision: value.revision);
    }
    if (edit != null) return null;
    final item = mine.where((v) => v.draftId != null).firstOrNull;
    final id = item?.draftId, revision = item?.draftRevision;
    if (id == null ||
        !wikiId.hasMatch(id) ||
        revision == null ||
        revision < 1) {
      return null;
    }
    return (id: id, revision: revision);
  }

  String? get proposal {
    final items = mine.map((v) => v.submissionId).nonNulls;
    if (items.contains(widget.proposal)) return widget.proposal;
    return edit?.pending?.id ?? items.firstOrNull;
  }

  bool get editable =>
      !session.closing &&
      (code.isEmpty
          ? widget.work.editMode != WikiWorkspaceEditMode.readOnly &&
                tree != null
          : edit?.canEdit == true &&
                edit!.editMode != WikiEditContextEditMode.readOnly);
  bool get direct {
    if (code.isNotEmpty) return edit?.canDirectPublish == true;
    final slug = campuses.where((v) => v.id == campus).firstOrNull?.slug ?? '';
    return widget.work.editMode == WikiWorkspaceEditMode.trustedPublish &&
        wikiId.hasMatch(section) &&
        allows(session.user, 'wiki.edit.trusted', (
          school: school,
          campus: slug,
          module: 'wiki',
        ), groupId: 'wiki.$section');
  }

  bool get locked =>
      busy ||
      stale ||
      refreshingConflict ||
      upload != null ||
      retryWrite != null;
  bool get validSlug =>
      slug.text.isEmpty ||
      RegExp(r'^[a-z0-9][a-z0-9-]{0,95}$').hasMatch(slug.text);
  bool get validBody =>
      !markdown.text.contains('\u0000') &&
      (markdown.text.length <= 65536 ||
          utf8.encode(markdown.text).length <= 262144);
  bool get canSave =>
      editable &&
      !locked &&
      (code.isNotEmpty || wikiId.hasMatch(section)) &&
      validBody &&
      title.text.runes.length <= 200 &&
      summary.text.runes.length <= 300 &&
      ![title, slug, summary].any((f) => f.text.contains('\u0000'));
  bool get canSubmit =>
      canSave &&
      validSlug &&
      [title, summary, markdown].every((v) => v.text.trim().isNotEmpty) &&
      (code.isEmpty || edit!.canSubmitReview || (direct && !review));

  @override
  void initState() {
    super.initState();
    if (!session.closing) {
      if (code.isNotEmpty) {
        unawaited(run(load));
      } else if (widget.work.editMode != WikiWorkspaceEditMode.readOnly) {
        unawaited(run(loadDirectory));
      }
    }
  }

  @override
  void dispose() {
    action.cancel();
    upload?.cancel();
    uploads.clear();
    retryWrite = null;
    edit = null;
    draft = null;
    tree = null;
    for (final field in [title, slug, markdown, summary]) {
      field.dispose();
    }
    super.dispose();
  }

  Future<void> loadDirectory() async {
    final data = await api.getSchoolWikiTree(
      school: school,
      cancelToken: action.cancelToken,
    );
    check();
    final schools = await api.listSchools(cancelToken: action.cancelToken);
    check();
    campuses =
        schools?.where((s) => s.slug == school).firstOrNull?.campuses ??
        const [];
    tree = data;
    section = data.sections.firstOrNull?.id ?? '';
  }

  void validateDraft(WikiDraft value, String page, String shortCode) {
    if (!wikiId.hasMatch(value.id) ||
        value.shortCode != shortCode ||
        value.pageId != page ||
        value.revision < 1) {
      throw const FormatException();
    }
  }

  Future<void> load({bool keep = false, bool withdrawn = false}) async {
    final latest = await api.getSchoolWikiEditContext(
      extra: NoStoreReceipt().extra,
      school: school,
      shortCode: code,
      cancelToken: action.cancelToken,
    );
    check();
    final previous = edit;
    if (latest.pageRevision < 1 ||
        previous != null && previous.pageId != latest.pageId ||
        draft != null && draft!.pageId != latest.pageId ||
        latest.pending != null && latest.pending!.shortCode != code) {
      throw const FormatException();
    }
    if (latest.draft case final d?) validateDraft(d, latest.pageId, code);
    edit = latest;
    refreshingConflict = false;
    if (keep) {
      conflict =
          conflict ||
          !withdrawn ||
          previous?.revision?.id != latest.revision?.id ||
          previous?.pageRevision != latest.pageRevision;
      if (draft?.id != latest.draft?.id ||
          draft?.revision != latest.draft?.revision) {
        stale = true;
        error = 'error.wiki_draft_changed';
      }
      if (previous?.canDirectPublish != latest.canDirectPublish) review = false;
      return;
    }
    draft = latest.draft;
    title.text = draft == null
        ? latest.revision?.title ?? ''
        : draft!.title ?? '';
    slug.text = draft == null ? latest.revision?.slug ?? '' : draft!.slug ?? '';
    markdown.text = draft == null ? latest.markdown : draft!.markdown ?? '';
    summary.text = draft?.summary ?? '';
    conflict = draft != null && draft!.baseRevisionId != latest.revision?.id;
    review = stale = dirty = false;
    uploads.clear();
    editorVersion++;
  }

  Future<void> run(Future<void> Function() task) async {
    if (!active || busy || upload != null) return;
    setState(() {
      busy = true;
      error = null;
      retryWrite = null;
    });
    try {
      await NativeRouteBody.run(context, task);
    } catch (failure) {
      if (!active) return;
      var key = problemKey(failure);
      if (key == 'error.wiki_base_changed' ||
          key == 'error.wiki_page_changed') {
        refreshingConflict = true;
        try {
          await load(keep: true);
          return;
        } catch (refreshError) {
          key = problemKey(refreshError);
        }
      }
      if (!active) return;
      if (key == 'error.wiki_draft_changed') stale = true;
      if (replayKey != null) retryWrite = task;
      error = key;
    } finally {
      if (active) setState(() => busy = false);
    }
  }

  // Only one write can be in flight. Reuse its key and freeze its input on
  // ambiguous failures, including a create whose response never arrived.
  Future<T> post<T>(Future<T> Function(String) send) async {
    check();
    try {
      final result = await send(replayKey ??= nonce());
      check();
      replayKey = null;
      return result;
    } catch (e) {
      final status = statusOf(e);
      if (status != null && status >= 400 && status < 500) replayKey = null;
      rethrow;
    }
  }

  Future<void> persist() async {
    if (code.isEmpty) {
      final created = await post(
        (key) => api.createSchoolWikiPage(
          school: school,
          idempotencyKey: key,
          cancelToken: action.cancelToken,
          body: CreatePageInputBody(
            sectionId: section,
            campusId: campus.isEmpty ? null : campus,
            parentId: parent?.id,
            title: title.text,
            slug: slug.text,
            summary: summary.text,
            markdown: markdown.text,
          ),
        ),
      );
      check();
      if (!wikiCode.hasMatch(created.page.shortCode)) {
        throw const FormatException();
      }
      validateDraft(created.draft, created.page.id, created.page.shortCode);
      code = created.page.shortCode;
      draft = created.draft;
      uploads.clear();
      dirty = false;
      return;
    }
    final latest = edit!;
    if (draft == null) {
      final result = await post(
        (key) => api.createSchoolWikiDraft(
          school: school,
          shortCode: code,
          idempotencyKey: key,
          cancelToken: action.cancelToken,
        ),
      );
      check();
      validateDraft(result, latest.pageId, code);
      if (result.revision != 1) {
        stale = true;
        error = 'error.wiki_draft_changed';
        return;
      }
      draft = result;
      if (result.baseRevisionId != latest.revision?.id ||
          result.pageRevision != latest.pageRevision) {
        refreshingConflict = true;
        await load(keep: true);
        return;
      }
    }
    final current = draft!;
    final rebase = conflict ? latest.revision?.id : null;
    if (rebase != null ||
        (current.title ?? '') != title.text ||
        (current.slug ?? '') != slug.text ||
        (current.markdown ?? '') != markdown.text ||
        (current.summary ?? '') != summary.text) {
      final saved = await api.saveMyWikiDraft(
        school: school,
        id: current.id,
        cancelToken: action.cancelToken,
        body: SaveDraftInputBody(
          title: title.text,
          slug: slug.text,
          markdown: markdown.text,
          summary: summary.text,
          expectedDraftRevision: current.revision,
          rebaseRevisionId: rebase,
        ),
      );
      check();
      validateDraft(saved, latest.pageId, code);
      if (saved.id != current.id || saved.revision <= current.revision) {
        throw const FormatException();
      }
      draft = saved;
    }
    uploads.clear();
    dirty = false;
    conflict = false;
  }

  void leave(String route, {String? proposal, bool target = true}) {
    if (!active) return;
    setState(() {
      finished = true;
      uploads.clear();
    });
    context.replace(
      context.route(route, {
        'school': school,
        if (target) 'code': code,
        'id': ?proposal,
      }),
    );
  }

  Future<void> save() async {
    final creating = code.isEmpty;
    await persist();
    if (!mounted || !active || conflict || stale) return;
    context.toast('wiki.saved');
    if (creating) leave('wikiEditor');
  }

  Future<void> submit() async {
    final requestReview = !direct || review;
    final creating = code.isEmpty;
    if (creating || draft != null) {
      await persist();
      if (!active || stale || conflict) return;
      if (creating) {
        final saved = draft!;
        await load();
        check();
        if (draft?.id != saved.id || draft?.revision != saved.revision) {
          stale = true;
          error = 'error.wiki_draft_changed';
          return;
        }
        if (conflict) return;
        review = requestReview && direct;
        if (!editable ||
            draft == null ||
            requestReview && !edit!.canSubmitReview ||
            !requestReview && !edit!.canDirectPublish) {
          error = 'error.forbidden';
          return;
        }
      }
    }
    final latest = edit!;
    final result = await post(
      (key) => api.submitSchoolWikiChange(
        school: school,
        shortCode: code,
        idempotencyKey: key,
        cancelToken: action.cancelToken,
        body: SubmitInputBody(
          expectedPageRevision: latest.pageRevision,
          baseRevisionId: latest.revision?.id,
          requestReview: requestReview,
          draftId: draft?.id,
          expectedDraftRevision: draft?.revision,
          title: draft == null ? title.text : null,
          slug: draft == null ? slug.text : null,
          markdown: draft == null ? markdown.text : null,
          summary: draft == null ? summary.text : null,
        ),
      ),
    );
    check();
    if (!mounted) return;
    if (result.state == WikiChangeState.published) {
      leave('wikiPage');
    } else {
      context.toast('academic.editor.pending');
      leave('wikiEditor', proposal: result.submissionId);
    }
  }

  Future<void> remove() async {
    final target = deleteTarget;
    if (locked ||
        target == null ||
        !await confirm(context, 'me.deleteDraftConfirm') ||
        !active ||
        locked ||
        target != deleteTarget) {
      return;
    }
    await run(() async {
      await api.deleteMyWikiDraft(
        school: school,
        id: target.id,
        body: DeleteDraftInputBody(expectedDraftRevision: target.revision),
        cancelToken: action.cancelToken,
      );
      final published = edit?.revision != null;
      if (mounted && published && context.canPop()) {
        context.pop();
      } else {
        leave(published ? 'wikiPage' : 'wiki', target: published);
      }
    });
  }

  Future<void> withdraw() async {
    final id = proposal;
    if (id == null || !wikiId.hasMatch(id)) return;
    await post(
      (key) => api.withdrawMyWikiSubmission(
        school: school,
        id: id,
        idempotencyKey: key,
        cancelToken: action.cancelToken,
      ),
    );
    check();
    setState(() => proposalVersion++);
    if (!session.closing) await load(keep: true, withdrawn: true);
  }

  Future<void> addImage() async {
    if (!active || locked || !editable) return;
    final request = PreviewCancellation();
    bool current() => active && upload == request && request.active;
    setState(() {
      upload = request;
      error = null;
    });
    try {
      final file = await session.runSystemPicker(
        () => session.picker.pick(image: true),
        cancel: request.cancelToken,
      );
      if (!current() || file == null) return;
      if (file.size <= 0 ||
          file.size > wikiImageLimit ||
          !RegExp(
            r'\.(?:png|jpe?g)$',
            caseSensitive: false,
          ).hasMatch(file.name)) {
        error = 'wiki.imageLimit';
        return;
      }
      final buffer = BytesBuilder();
      final stream = file.bytes.map((chunk) {
        if (!current() || buffer.length + chunk.length > file.size) {
          throw const FormatException();
        }
        buffer.add(chunk);
        return chunk;
      });

      final id = await session.http.upload(
        (name: file.name, size: file.size, bytes: stream),
        CreateUploadBodyPurpose.wikiImage,
        schoolSlug: school,
        cancellation: request,
        progress: (sent) {
          if (current()) setState(() => progress = sent / file.size);
        },
        onComplete: (result) {
          if (result.detectedMime != null &&
              !const {
                'image/png',
                'image/jpeg',
              }.contains(result.detectedMime)) {
            throw const FormatException();
          }
        },
      );
      if (!current()) return;
      if (!wikiId.hasMatch(id)) throw const FormatException();
      if (buffer.isEmpty) {
        // A deduplicated upload can finish before the picker was read.
        final source = StreamIterator(stream);
        unawaited(request.cancelToken.whenCancel.then((_) => source.cancel()));
        try {
          while (await source.moveNext()) {
            if (!current()) return;
          }
        } finally {
          await source.cancel();
        }
      }
      if (!current()) return;
      if (buffer.length != file.size) throw const FormatException();
      // Staging has no read endpoint. Retain at most one preview budget in
      // this editor. Evicted images become readable again once bound to a draft.
      uploads.remove(id);
      var total = uploads.values.fold(0, (sum, data) => sum + data.length);
      for (final key in uploads.keys.toList()) {
        if (total + buffer.length <= previewLimit) break;
        total -= uploads[key]!.length;
        uploads[key] = Uint8List(0);
      }
      uploads[id] = buffer.takeBytes();
      final alt = file.name.replaceAll(RegExp(r'[\\\[\]\r\n]'), '');
      _insert(markdown, '![$alt](wiki-asset://$id)', '');
      bodyVersion++;
      dirty = true;
    } catch (e) {
      if (current()) error = problemKey(e);
    } finally {
      if (mounted && upload == request) {
        setState(() {
          upload = null;
          progress = null;
        });
      }
    }
  }

  Widget input(String key, TextEditingController control, int max) => TextField(
    key: ValueKey(key),
    controller: control,
    maxLength: max,
    readOnly: locked,
    enableSuggestions: false,
    autocorrect: false,
    decoration: InputDecoration(
      floatingLabelBehavior: FloatingLabelBehavior.auto,
      labelText: context.tr(key),
      errorText: control == slug && !validSlug
          ? context.tr('error.invalid')
          : null,
    ),
    onChanged: (_) => setState(() => dirty = true),
  );

  Future<void> chooseParent() async {
    final rows = directory(tree!.pages)
        .where((v) => v.depth < 5 && wikiId.hasMatch(v.page.id));
    var matches = rows.toList();
    void select(BuildContext c, WikiEntry? value) {
      if (!active || locked) return;
      setState(() => parent = value);
      c.pop();
    }

    await wikiSheet(
      context,
      context.tr('wiki.parent'),
      StatefulBuilder(
        builder: (c, set) => Column(
          children: [
            ShSearchField(
              hint: c.tr('common.searchOptions'),
              onSubmit: (query) {
                final term = query.toLowerCase();
                set(
                  () => matches = rows
                      .where(
                        (row) =>
                            row.page.title.toLowerCase().contains(term) ||
                            row.page.shortCode.contains(term),
                      )
                      .toList(),
                );
              },
            ),
            Expanded(
              child: ListView.builder(
                itemCount: matches.length + 1,
                itemBuilder: (c, index) {
                  if (index == 0) {
                    return ListTile(
                      title: const Text('—'),
                      selected: parent == null,
                      onTap: () => select(c, null),
                    );
                  }
                  final row = matches[index - 1];
                  return Padding(
                    padding: EdgeInsetsDirectional.only(
                      start: row.depth * 12.0,
                    ),
                    child: ListTile(
                      title: Text(row.page.title),
                      subtitle: Text(row.page.shortCode),
                      selected: parent?.id == row.page.id,
                      onTap: () => select(c, row.page),
                    ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
      list: true,
    );
  }

  Widget location(BuildContext c) {
    final data = tree!;
    return IgnorePointer(
      ignoring: locked,
      child: StackList([
        Choice(
          c.tr('wiki.section'),
          section,
          {
            for (final s in data.sections)
              s.id: s.names[session.http.locale] ?? s.names['zh-CN'] ?? s.slug,
          },
          (v) => setState(() {
            section = v;
            review = false;
          }),
        ),
        Choice(
          c.tr('catalog.campus'),
          campus,
          {
            '': c.tr('wiki.schoolWide'),
            for (final place in campuses) place.id: place.name,
          },
          (v) => setState(() {
            campus = v;
            review = false;
          }),
        ),
        ListTile(
          title: Text(c.tr('wiki.parent')),
          subtitle: Text(parent?.title ?? '—'),
          trailing: const ShIcon(ShIconName.folderOpen),
          onTap: locked ? null : chooseParent,
        ),
      ]),
    );
  }

  Future<void> retry() async {
    if (session.closing) {
      widget.reload();
    } else if (retryWrite case final task?) {
      await run(task);
    } else if (refreshingConflict) {
      await run(() => load(keep: true));
    } else if (code.isEmpty) {
      await run(loadDirectory);
    } else {
      await run(load);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (finished) return box(const SizedBox.shrink());
    final c = context;
    final id = proposal,
        mode = edit?.editMode.value ?? widget.work.editMode.value;
    final retrying = retryWrite != null;
    final hasDraft = deleteTarget != null;
    final canReload =
        stale ||
        refreshingConflict ||
        retrying ||
        (!editable && !session.closing);
    final needConfirmation = dirty || retrying || upload != null;
    return PopScope(
      canPop: !needConfirmation,
      onPopInvokedWithResult: (popped, _) async {
        if (popped || !active || !needConfirmation) return;
        if (await confirm(
              context,
              retrying ? 'common.leaveUncertain' : 'common.leaveUnsaved',
            ) &&
            active &&
            context.mounted) {
          context.finishPage();
        }
      },
      child: slivers([
        box(
          StackList([
            if (code.isEmpty)
              Text(c.tr('wiki.new'), style: Theme.of(c).textTheme.titleLarge),
            Text(
              [
                c.tr('wiki.$mode'),
                if (edit != null) c.tr('wiki.${edit!.protection}'),
              ].join(' · '),
            ),
            if (busy) const LinearProgressIndicator(),
            if (error != null) ...[
              Semantics(
                liveRegion: true,
                child: Text(
                  c.tr(error!),
                  style: TextStyle(color: Theme.of(c).colorScheme.error),
                ),
              ),
              if (retrying) Text(c.tr('common.uncertain')),
              if (canReload)
                TextButton(
                  onPressed: busy ? null : retry,
                  child: Text(
                    c.tr(
                      retrying
                          ? 'common.retryOriginal'
                          : stale
                          ? 'wiki.reload'
                          : 'common.retry',
                    ),
                  ),
                ),
            ],
          ]),
        ),
        if (id != null && wikiId.hasMatch(id))
          _Proposal(
            school,
            code,
            id,
            locked ? null : () => run(withdraw),
            key: ValueKey((id, proposalVersion)),
          ),
        if (!busy && !editable && error == null && mode != 'read_only')
          box(Text(c.tr('wiki.read_only'))),
        if (editable) ...[
          box(
            StackList([
              if (code.isEmpty) location(c),
              if (code.isEmpty && section.isEmpty) Text(c.tr('common.empty')),
              input('wiki.article', title, 200),
              input('wiki.slug', slug, 96),
              if (conflict) ...[
                Text(
                  c.tr('wiki.merge'),
                  style: Theme.of(c).textTheme.titleMedium,
                ),
                Text(
                  [
                    edit?.revision?.title,
                    edit?.revision?.slug,
                  ].whereType<String>().join(' · '),
                ),
              ],
            ]),
          ),
          if (conflict) WikiChanges(edit!.markdown, markdown.text),
          box(
            StackList([
              _Markdown(
                key: ValueKey(editorVersion),
                school: school,
                control: markdown,
                locked: locked,
                addImage: addImage,
                changed: () => setState(() {
                  bodyVersion++;
                  dirty = true;
                }),
              ),
              if (!validBody) Text(c.tr('error.invalid')),
              if (upload != null) ...[
                LinearProgressIndicator(value: progress),
                TextButton(
                  onPressed: () => setState(() {
                    upload?.cancel();
                    upload = null;
                    progress = null;
                  }),
                  child: Text(c.tr('common.cancel')),
                ),
              ],
              input('wiki.summary', summary, 300),
              if (direct) ...[
                Text(c.tr('wiki.hold')),
                CheckboxListTile(
                  value: review,
                  title: Text(c.tr('wiki.requestReview')),
                  onChanged: locked
                      ? null
                      : (v) => setState(() => review = v == true),
                ),
              ],
              Wrap(
                alignment: WrapAlignment.end,
                spacing: ShSharedTokens.spaceItem,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  if (error == null)
                    ShDraftStatus(
                      dirty: dirty,
                      busy: busy || upload != null,
                      saved: hasDraft && !stale,
                    ),
                  OutlinedButton(
                    onPressed: canSave ? () => run(save) : null,
                    child: Text(c.tr('academic.editor.saveDraft')),
                  ),
                  FilledButton(
                    onPressed: canSubmit ? () => run(submit) : null,
                    child: Text(
                      c.tr(
                        conflict
                            ? 'common.retryOriginal'
                            : direct && !review
                            ? 'wiki.publish'
                            : 'wiki.review',
                      ),
                    ),
                  ),
                ],
              ),
            ]),
          ),
        ],
        if (hasDraft)
          box(
            TextButton(
              onPressed: locked ? null : remove,
              child: Text(c.tr('me.deleteDraft')),
            ),
          ),
        if (editable &&
            validBody &&
            markdown.text.trim().isNotEmpty &&
            !stale) ...[
          box(ShSectionHeader(c.tr('wiki.preview'))),
          _Preview(
            school,
            code,
            markdown.text,
            edit?.revision?.id ?? '',
            draft?.id,
            uploads,
            leaveMessage: !needConfirmation
                ? null
                : retrying
                ? 'common.leaveUncertain'
                : 'common.leaveUnsaved',
            key: ValueKey((
              code,
              bodyVersion,
              draft?.id,
              draft?.revision,
              edit?.revision?.id,
              editorVersion,
            )),
          ),
        ],
      ]),
    );
  }
}
