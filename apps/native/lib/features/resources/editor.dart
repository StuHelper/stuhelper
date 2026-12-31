part of 'resources.dart';

Widget upload(BuildContext c) {
  final api = c.session.api, school = c.school, code = c.param('code');
  return Load<({Meta meta, Resource? row})>(
    key: ValueKey((school, code)),
    () async {
      final row = code.isEmpty ? null : await _mine(api, code, school);
      if (row != null &&
          (!_editable(row) ||
              row.version.files.any(
                (file) => file.mediaAssetId?.isNotEmpty != true,
              ))) {
        throw const FormatException();
      }
      final meta = await api.resourceMeta(school: school);
      return (row: row, meta: meta);
    },
    (result, reload) => result.meta.uploadEnabled
        ? _Editor(
            school: school,
            meta: result.meta,
            row: result.row,
            course: c.param('course'),
            directory: c.param('directory'),
          )
        : StackList([
            Text(c.tr('notFound.disabled')),
            TextButton(onPressed: reload, child: Text(c.tr('common.retry'))),
          ]),
  );
}

class _Attachment {
  _Attachment(this.id, this.name, this.sha, {this.checked});
  final String id, name, sha;
  String? checked, duplicate;
}

class _Editor extends StatefulWidget {
  const _Editor({
    required this.school,
    required this.meta,
    required this.row,
    required this.course,
    required this.directory,
  });
  final String school, course, directory;
  final Meta meta;
  final Resource? row;
  @override
  State<_Editor> createState() => _EditorState();
}

class _EditorState extends State<_Editor> {
  late final session = context.session;
  late final r = widget.row;
  late final version = r?.version;
  late Meta meta = widget.meta;
  late String? baseId = r?.id;
  late String? baseCode = r?.shortCode;
  late int? revision = r?.revision;
  late String? course =
      r?.courseId ?? (widget.course.isEmpty ? null : widget.course);
  late String? directory =
      r?.directoryId ??
      (r != null || course == null || widget.directory.isEmpty
          ? null
          : widget.directory);
  late String? teacher = r?.teacherId, term = r?.termId;
  late String? category = version?.categoryId;
  late String title = version?.title ?? '',
      description = version?.description ?? '';
  late String tags = version?.tags?.join(', ') ?? '';
  late String author = version?.originAuthor ?? '',
      source = version?.originSource ?? '',
      license = version?.originLicense ?? '';
  late String origin = version?.originKind.value ?? 'original';
  late EditAccess access = EditAccess.fromJson(
    version?.access.value ?? 'public',
  );
  late final attrs = <String, String>{
    for (final entry
        in version?.attributes?.entries ?? const <MapEntry<String, Object?>>[])
      entry.key: entry.value?.toString() ?? '',
  };
  late final files = [
    for (final f in version?.files ?? const <ResourceFile>[])
      _Attachment(f.mediaAssetId!, f.displayName, f.sha256, checked: course),
  ];
  bool accepted = false,
      dirty = false,
      writing = false,
      busy = false,
      exiting = false;
  PreviewCancellation? transfer;
  double progress = 0;
  String? transferring, transferError;
  ({Edit body, bool submit, String key})? saveAttempt;
  ({String id, int revision, String key})? submitAttempt;
  bool get retrying => saveAttempt != null || submitAttempt != null;
  bool get locked => retrying || busy || writing;
  bool get canChange => r?.state != 'published';
  bool get needLicense =>
      origin == 'original' && (meta.uploadLicense == null || !accepted);
  List<AttributeField> get fields =>
      meta.categories
          .where((item) => item.id == category)
          .firstOrNull
          ?.fieldsSchema ??
      [];
  String get school => widget.school;
  late final epoch = session.sessionEpoch,
      schoolEpoch = session.schoolEpoch,
      denial = session.denialEpoch;
  bool get active =>
      mounted &&
      session.sessionEpoch == epoch &&
      session.schoolEpoch == schoolEpoch &&
      session.denialEpoch == denial;

  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(clear);
  }

  void clear() {
    transfer?.cancel();
    if (mounted) setState(() => accepted = false);
  }

  @override
  void dispose() {
    transfer?.cancel();
    session.sensitive.removeListener(clear);
    super.dispose();
  }

  void edit(VoidCallback update) {
    if (!locked && active) {
      setState(() {
        update();
        dirty = true;
      });
    }
  }

  void selectCourse(CourseItem? item) {
    if (!canChange || item == null || course == item.id) return;
    edit(() {
      course = item.id;
      directory = teacher = null;
      for (final file in files) {
        file.checked = null;
        file.duplicate = null;
      }
    });
    if (files.isNotEmpty) unawaited(checkAfterChange());
  }

  Future<void> checkAfterChange() async {
    try {
      await NativeRouteBody.run(context, () => runTransfer(false));
    } catch (error) {
      if (mounted) context.toast(problemKey(error));
    }
  }

  Future<void> runTransfer(bool pick) async {
    if (locked || course == null || !meta.uploadEnabled || !active) return;
    final token = transfer = PreviewCancellation();
    bool current() => active && token.active && transfer == token;
    setState(() {
      busy = true;
      transferError = null;
      progress = 0;
    });
    try {
      if (pick) {
        if (files.length >= meta.maxFiles) throw const FormatException();
        final file = await session.runSystemPicker(
          () => session.picker.pick(),
          cancel: token.cancelToken,
        );
        if (!current() || file == null) return;
        if (file.size <= 0 || file.name.trim().isEmpty) {
          throw const FormatException();
        }
        if (file.size > meta.maxBytes) {
          if (mounted) context.toast('error.payload_too_large');
          return;
        }
        setState(() => transferring = file.name);
        String? digest;
        final id = await session.http.upload(
          file,
          CreateUploadBodyPurpose.resourceFile,
          schoolSlug: school,
          cancellation: token,
          onComplete: (upload) => digest = upload.sha256,
          progress: (n) {
            if (current()) setState(() => progress = n / file.size);
          },
        );
        if (!current()) return;
        if (files.any((x) => x.id == id) || digest == null) {
          throw const FormatException();
        }
        setState(() {
          transferring = null;
          files.add(_Attachment(id, file.name, digest!));
          dirty = true;
        });
      }
      for (final file in files) {
        if (file.checked == course) continue;
        if (!RegExp(r'^[0-9a-f]{64}$').hasMatch(file.sha)) {
          throw const FormatException();
        }
        final duplicates = await session.api.duplicateResources(
          school: school,
          courseId: course!,
          sha256: file.sha,
          cancelToken: token.cancelToken,
        );
        if (!current()) return;
        setState(() {
          file.checked = course;
          file.duplicate = duplicates
              ?.where(
                (item) =>
                    item.school == school && item.shortCode != r?.shortCode,
              )
              .firstOrNull
              ?.shortCode;
        });
      }
    } catch (e) {
      if (current()) {
        transferError = problemKey(e);
        rethrow;
      }
    } finally {
      if (mounted) {
        setState(() {
          busy = false;
          transferring = null;
          transfer = null;
        });
      }
    }
  }

  Edit body() {
    if (!meta.uploadEnabled ||
        course == null ||
        category == null ||
        files.isEmpty ||
        files.length > meta.maxFiles ||
        title.trim().isEmpty ||
        title.runes.length > 200 ||
        description.runes.length > 5000 ||
        author.runes.length > 200 ||
        license.runes.length > 100 ||
        origin == 'known' &&
            (source.trim().isEmpty || source.runes.length > 500) ||
        needLicense ||
        files.any((x) => x.checked != course)) {
      throw const FormatException();
    }
    final values = <String, Object?>{};
    for (final field in fields) {
      final raw = attrs[field.key] ?? '';
      if (raw.isEmpty) continue;
      if (field.type == AttributeFieldType.integer) {
        final number = int.tryParse(raw, radix: 10);
        if (number == null || number.abs() > 1000000000000) {
          throw const FormatException();
        }
        values[field.key] = number;
      } else {
        if (utf8.encode(raw).length > 500 ||
            field.type == AttributeFieldType.choice &&
                field.choices?.contains(raw) != true) {
          throw const FormatException();
        }
        values[field.key] = raw;
      }
    }
    final chosen = <String, String>{};
    for (final tag
        in tags
            .split(RegExp(r'[,\uFF0C\n]'))
            .map((s) => s.trim())
            .where((s) => s.isNotEmpty)) {
      if (tag.runes.length > 64) throw const FormatException();
      chosen.putIfAbsent(tag.toLowerCase(), () => tag);
    }
    if (chosen.length > 20) throw const FormatException();
    final agreement = origin == 'original' ? meta.uploadLicense : null;
    return Edit(
      title: title.trim(),
      description: description,
      categoryId: category!,
      courseId: course!,
      access: access,
      originKind: EditOriginKind.fromJson(origin),
      originAuthor: author.isEmpty ? null : author,
      originSource: origin == 'known' ? source : null,
      originLicense: license.isEmpty ? null : license,
      uploadLicenseVersion: agreement?.version,
      uploadLicenseDigest: agreement?.digest,
      teacherId: teacher,
      termId: term,
      directoryId: directory,
      attributes: values,
      tags: chosen.values.toList(),
      mediaAssetIds: files.map((f) => f.id).toList(),
    );
  }

  Future<void> persist({bool? submit}) async {
    if (writing || busy || !active || session.closing || !meta.uploadEnabled) {
      return;
    }
    if (submit != null) {
      if (retrying) return;
      saveAttempt = (body: body(), submit: submit, key: nonce());
    }
    if (!retrying) return;
    FocusScope.of(context).unfocus();
    setState(() => writing = true);
    try {
      final save = saveAttempt;
      if (save != null) {
        final receipt = baseId == null
            ? await session.api.createResource(
                school: school,
                idempotencyKey: save.key,
                body: save.body,
              )
            : await session.api.editResource(
                id: baseId!,
                idempotencyKey: save.key,
                body: EditInputBody.fromJson({
                  ...save.body.toJson(),
                  'expected_revision': revision,
                }),
              );
        if (!active) return;
        baseId = receipt.id;
        baseCode = receipt.shortCode;
        revision = receipt.revision;
        saveAttempt = null;
        dirty = false;
        if (save.submit) {
          submitAttempt = (
            id: receipt.id,
            revision: receipt.revision,
            key: nonce(),
          );
        }
      }
      final pending = submitAttempt;
      if (pending != null) {
        await session.api.submitResource(
          id: pending.id,
          idempotencyKey: pending.key,
          body: ExpectedRevision(expectedRevision: pending.revision),
        );
        if (!active) return;
        submitAttempt = null;
      }
      if (mounted) {
        exiting = true;
        if (context.canPop()) {
          context.pop();
        } else {
          context.go(
            context.route('resources', {'school': school, 'mine': '1'}),
          );
        }
      }
    } catch (error) {
      if (!active) return;
      final status = statusOf(error);
      if (status != null && status >= 400 && status < 500) {
        saveAttempt = null;
        submitAttempt = null;
        if (status == 409) {
          accepted = false;
          final next = await session.api.resourceMeta(school: school);
          if (active) meta = next;
        }
      }
      rethrow;
    } finally {
      if (mounted) setState(() => writing = false);
    }
  }

  Widget courseOptions(BuildContext c) {
    if (!canChange) {
      Widget association(String key, String? value) => ListTile(
        title: Text(c.tr(key)),
        subtitle: Text(value ?? c.tr('common.notProvided')),
      );
      return StackList([
        association('academic.course', r!.courseName),
        if (directory != null)
          Load(
            () => session.api.listPublicResourceDirectories(
              school: school,
              courseId: course!,
            ),
            (rows, _) => association(
              'resources.directory',
              directoryOptions(c, rows ?? [], course!)[directory],
            ),
          ),
        if (teacher != null)
          Load(
            () => session.api.listSchoolCourses(
              school: school,
              id: course,
              limit: 1,
            ),
            (page, _) => association(
              'academic.feed.teacher',
              page.items
                  .where((row) => row.id == course)
                  .firstOrNull
                  ?.teachers
                  .where((row) => row.id == teacher)
                  .firstOrNull
                  ?.name,
            ),
          ),
        if (term != null)
          Load(
            () => session.api.listTerms(school: school),
            (terms, _) => association(
              'academic.feed.term',
              terms?.where((row) => row.id == term).firstOrNull?.name,
            ),
          ),
      ]);
    }
    if (course == null) {
      return _coursePicker(c, school, null, null, selectCourse);
    }
    return Load(
      key: ValueKey(course),
      () => session.api.listSchoolCourses(school: school, id: course, limit: 1),
      (page, _) {
        final item = page.items.where((item) => item.id == course).firstOrNull;
        return StackList([
          _coursePicker(c, school, course, item?.name, selectCourse),
          _directoryPicker(
            c,
            school,
            course!,
            directory,
            (v) => edit(() => directory = v),
          ),
          Choice<String>(c.tr('academic.feed.teacher'), teacher ?? '', {
            '': c.tr('common.notSpecified'),
            for (final teacher in item?.teachers ?? const <TeacherRef>[])
              teacher.id: teacher.name,
          }, (v) => edit(() => teacher = v.isEmpty ? null : v)),
        ]);
      },
    );
  }

  Widget textInput(
    String key,
    String initial,
    ValueChanged<String> change,
    int limit, {
    bool multiline = false,
  }) => TextFormField(
    key: ValueKey(key),
    initialValue: initial,
    maxLength: limit,
    minLines: multiline ? 2 : 1,
    maxLines: multiline ? 5 : 1,
    decoration: InputDecoration(
      floatingLabelBehavior: FloatingLabelBehavior.auto,
      labelText: context.tr(key),
      border: const OutlineInputBorder(),
    ),
    onChanged: (s) => edit(() => change(s)),
  );

  @override
  Widget build(BuildContext c) {
    if (!active) return const SizedBox.shrink();
    if (!meta.uploadEnabled) return Text(c.tr('notFound.disabled'));
    final agreement = meta.uploadLicense;
    final missing = files.any((file) => file.checked != course);
    final missingFields = [
      if (title.trim().isEmpty || title.runes.length > 200)
        c.tr('resources.name'),
      if (course == null) c.tr('academic.course'),
      if (category == null) c.tr('resources.category'),
      if (files.isEmpty || missing) c.tr('resources.files'),
      if (origin == 'known' && source.trim().isEmpty) c.tr('resources.source'),
      if (needLicense) c.tr('resources.uploadLicense'),
      for (final f in fields)
        if ((attrs[f.key] ?? '').isNotEmpty &&
            ((f.type == AttributeFieldType.integer &&
                    (int.tryParse(attrs[f.key]!)?.abs() ?? 1000000000001) >
                        1000000000000) ||
                (f.type == AttributeFieldType.choice &&
                    f.choices?.contains(attrs[f.key]) != true) ||
                utf8.encode(attrs[f.key]!).length > 500))
          _name(c, f.names),
    ];
    final blocked =
        missingFields.isNotEmpty ||
        locked ||
        needLicense ||
        files.isEmpty ||
        missing ||
        session.closing;
    return PopScope(
      canPop: exiting || !(dirty || locked),
      onPopInvokedWithResult: (popped, _) async {
        if (popped || exiting || !active) return;
        if (await confirm(
              c,
              retrying ? 'common.leaveUncertain' : 'common.leaveUnsaved',
            ) &&
            c.mounted) {
          exiting = true;
          c.finishPage();
        }
      },
      child: StackList([
        if (retrying && !writing) ...[
          Text(c.tr('common.uncertain')),
          Run(c.tr('common.retryOriginal'), () => persist(), filled: true),
        ],
        AbsorbPointer(
          absorbing: locked,
          child: StackList([
            textInput('resources.name', title, (v) => title = v, 200),
            courseOptions(c),
            if (canChange)
              Load(
                () => session.api.listTerms(school: school),
                (terms, _) => Choice<String>(
                  c.tr('academic.feed.term'),
                  term ?? '',
                  {
                    '': c.tr('common.notSpecified'),
                    for (final row in terms ?? const <Term>[]) row.id: row.name,
                  },
                  (v) => edit(() => term = v.isEmpty ? null : v),
                ),
              ),
            Choice(
              c.tr('resources.category'),
              category,
              categories(c, meta),
              (v) => edit(() {
                if (category != v) {
                  category = v;
                  attrs.clear();
                }
              }),
            ),
            for (final attr in fields)
              if (attr.type == AttributeFieldType.choice)
                Choice<String>(
                  _name(c, attr.names),
                  attrs[attr.key] ?? '',
                  {
                    '': c.tr('common.notSpecified'),
                    for (final value in attr.choices ?? const <String>[])
                      value: value,
                  },
                  (v) => edit(() => attrs[attr.key] = v),
                  key: ValueKey((category, attr.key)),
                )
              else
                TextFormField(
                  key: ValueKey((category, attr.key)),
                  initialValue: attrs[attr.key] ?? '',
                  keyboardType: attr.type == AttributeFieldType.integer
                      ? const TextInputType.numberWithOptions(signed: true)
                      : TextInputType.text,
                  decoration: InputDecoration(
                    floatingLabelBehavior: FloatingLabelBehavior.auto,
                    labelText: _name(c, attr.names),
                  ),
                  onChanged: (v) => edit(() => attrs[attr.key] = v),
                ),
            textInput(
              'resources.description',
              description,
              (v) => description = v,
              5000,
              multiline: true,
            ),
            Choice(c.tr('resources.access'), access, {
              for (final item in EditAccess.values)
                item: c.tr('resources.${item.value}'),
            }, (v) => edit(() => access = v)),
            textInput(
              'resources.tags',
              tags,
              (v) => tags = v,
              1320,
              multiline: true,
            ),
            Text(c.tr('tags.hint', {'max': 20})),
            Choice(
              c.tr('resources.origin'),
              origin,
              {
                for (final kind in EditOriginKind.values)
                  kind.value: c.tr('resources.${kind.value}'),
              },
              (v) => edit(() {
                origin = v;
                accepted = false;
              }),
            ),
            if (origin == 'known')
              textInput('resources.source', source, (v) => source = v, 500),
            textInput('resources.author', author, (v) => author = v, 200),
            textInput('resources.license', license, (v) => license = v, 100),
            Text(
              '${c.tr('resources.files')} · \u2066${files.length}/${meta.maxFiles}\u2069 · \u2066${formatBytes(meta.maxBytes)}\u2069',
            ),
            for (final file in files)
              ListTile(
                title: Text(file.name),
                leading: file.checked == course && course != null
                    ? const ShIcon(ShIconName.check)
                    : busy
                    ? const SizedBox.square(
                        dimension: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : Tooltip(
                        message: c.tr('common.retry'),
                        child: ShIcon(
                          ShIconName.circleAlert,
                          color: c.tokens.danger,
                        ),
                      ),
                subtitle: file.duplicate == null
                    ? null
                    : TextButton(
                        onPressed: () => c.visit('resource', {
                          'code': file.duplicate!,
                          'school': school,
                        }),
                        child: Text(c.tr('resources.duplicate')),
                      ),
                trailing: IconButton(
                  onPressed: () => edit(() => files.remove(file)),
                  tooltip: c.tr('common.remove'),
                  icon: const ShIcon(ShIconName.x),
                ),
              ),
            if (missing)
              Run(
                '${c.tr('common.retry')} · ${c.tr('resources.duplicate')}',
                () => runTransfer(false),
              ),
            Run(
              c.tr('resources.files'),
              locked || course == null || files.length >= meta.maxFiles
                  ? null
                  : () => runTransfer(true),
            ),
            if (origin == 'original')
              if (agreement == null)
                Text(c.tr('resources.uploadLicenseUnavailable'))
              else ...[
                ListTile(
                  title: Text(c.tr('legal.readFull')),
                  subtitle: Text(
                    c.tr('consent.version', {'version': agreement.version}),
                  ),
                  trailing: const ShIcon(ShIconName.chevronRight),
                  onTap: () => c.visit('legalReading', {
                    'slug': agreement.slug,
                    'version': agreement.version,
                    'digest': agreement.digest,
                  }),
                ),
                CheckboxListTile(
                  value: accepted,
                  onChanged: (v) => edit(() => accepted = v == true),
                  title: Text(
                    c.tr('consent.agree', {
                      'name': c.tr('resources.uploadLicense'),
                    }),
                  ),
                ),
              ],
          ]),
        ),
        if (busy) ...[
          if (transferring != null)
            Text('$transferring · ${(progress * 100).round()}%'),
          LinearProgressIndicator(
            value: transferring == null ? null : progress,
          ),
          TextButton(
            onPressed: () => transfer?.cancel(),
            child: Text(c.tr('common.cancel')),
          ),
        ],
        if (!retrying || writing)
          Wrap(
            alignment: WrapAlignment.end,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ShDraftStatus(
                dirty: dirty,
                busy: busy || writing,
                saved: r?.state == 'draft',
                error: transferError,
              ),
              if (missingFields.isNotEmpty)
                Text(
                  c.tr('academic.editor.missing', {
                    'items': missingFields.join(' · '),
                  }),
                ),
              Run(
                c.tr('resources.draft'),
                blocked ? null : () => persist(submit: false),
              ),
              Run(
                c.tr('common.submit'),
                blocked ? null : () => persist(submit: true),
                filled: true,
              ),
            ],
          ),
      ]),
    );
  }
}
