import 'dart:async';

import '../../core/ui.dart';
import '../../platform/memory_preview.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

Map<String, String> categories(BuildContext c, Meta meta) => {
  for (final category in meta.categories)
    if (category.id != null && category.status == TaxonomyItemStatus.active)
      category.id!:
          category.names[c.session.http.locale] ??
          category.names['zh-CN'] ??
          category.slug ??
          '',
};

Widget resources(BuildContext c) {
  final api = c.session.api, school = c.school;
  return Load.sliver(() => api.resourceMeta(school: school), (meta, reload) {
    String? category;
    var mine = c.param('mine') == '1';
    return StatefulBuilder(
      builder: (context, set) => slivers([
        box(
          StackList([
            if (meta.uploadEnabled && !c.session.closing)
              FilledButton(
                onPressed: () => c.visit('upload'),
                child: Text(c.tr('resources.new')),
              ),
            SwitchListTile(
              value: mine,
              onChanged: (v) => set(() => mine = v),
              title: Text(c.tr('resources.mine')),
            ),
            if (!mine)
              Choice(c.tr('resources.category'), category, {
                '': c.tr('common.all'),
                ...categories(c, meta),
              }, (v) => set(() => category = v)),
          ]),
        ),
        Filtered(
          (q) => resourceRows(c, query: q, mine: mine, category: category),
          key: ValueKey(mine),
        ),
      ]),
    );
  });
}

Widget resourceRows(
  BuildContext c, {
  String query = '',
  String? school,
  String? courseId,
  String? category,
  bool mine = false,
}) {
  final api = c.session.api, slug = school ?? c.school;
  return Pages<Resource>(
    (cursor) async {
      final page = mine
          ? await api.myResources(cursor: cursor)
          : await api.browseResources(
              school: slug,
              cursor: cursor,
              courseId: courseId,
              categoryId: category == '' ? null : category,
              q: query.isEmpty ? null : query,
            );
      return (items: page.items, next: page.nextCursor);
    },
    (r, refresh) => ShCard(
      ShCompactRow(
        r.version.title,
        icon: Icons.description_outlined,
        caption: [r.courseName, r.shortCode, ...?r.version.tags].join(' · '),
        trailing: moderationMenu(c, r, refresh),
        onTap: () async {
          await c.push<void>(
            c.route('resource', {
              'code': r.shortCode,
              'school': r.school,
              if (mine) 'mine': '1',
            }),
          );
          if (mine) refresh();
        },
      ),
      inset: 0,
    ),
    key: ValueKey((mine, category, query, courseId)),
  );
}

class ResourceScreen extends StatefulWidget {
  const ResourceScreen({super.key});
  @override
  State<ResourceScreen> createState() => _ResourceState();
}

class _ResourceState extends State<ResourceScreen> {
  late final session = context.session;
  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(clear);
  }

  @override
  void dispose() {
    session.sensitive.removeListener(clear);
    session.http.closePreviews();
    unawaited(session.files.clear());
    super.dispose();
  }

  int generation = 0;
  void clear() {
    if (mounted) setState(() => generation++);
  }

  @override
  Widget build(BuildContext context) {
    final c = context,
        api = session.api,
        code = c.param('code'),
        mine = c.param('mine') == '1';
    return Load(
      protectedContent: false,
      () async => mine
          ? (await api.myResources(shortCode: code)).items.first
          : await api.resourceDetail(id: code),
      (r, refresh) {
        final version = r.version;
        Future<void> request(
          RequestBodyKind kind,
          String reason, [
          String? category,
        ]) async {
          final receipt = await api.requestResource(
            id: r.id,
            idempotencyKey: nonce(),
            body: RequestBody(kind: kind, reason: reason, category: category),
          );
          if (c.mounted) await showTaskReceipt(c, receipt.taskId);
        }

        final banners = [
          for (final ext in c.extensions)
            ?ext.resourceBannerBuilder?.call(c, r, refresh),
        ];
        return StackList([
          ...banners,
          Tile(
            version.title,
            caption: [
              r.courseName,
              version.description,
              version.originAuthor,
              version.originSource,
              version.originLicense,
            ].whereType<String>().join('\n'),
            menu: moderationMenu(c, r, refresh),
            actions: [
              if (c.allowed('favorites') && !session.closing)
                favorite(c, 'resource', r.id),
              if (!r.mine && r.state == 'published')
                report(
                  c,
                  (category, reason) =>
                      request(RequestBodyKind.report, reason, category),
                  label: 'resources.report',
                ),
              if (r.mine) ...[
                if (!session.closing &&
                    version.state != 'pending' &&
                    (r.state == 'draft' || r.state == 'published'))
                  Run(c.tr('resources.edit'), () async {
                    await c.push<void>(
                      c.route('upload', {'code': code, 'school': r.school}),
                    );
                    refresh();
                  }),
                if (r.state == 'draft')
                  Run(c.tr('resources.delete'), () async {
                    if (!await confirm(c, 'resources.confirmDelete') ||
                        !c.mounted) {
                      return;
                    }
                    await api.deleteResource(
                      id: r.id,
                      idempotencyKey: nonce(),
                      body: ExpectedRevision(expectedRevision: r.revision),
                    );
                    if (c.mounted) c.pop();
                  }),
                if (const {'published', 'hidden', 'removed'}.contains(r.state))
                  Run(
                    c.tr(
                      r.state == 'published'
                          ? 'resources.delete_request'
                          : 'resources.appeal',
                    ),
                    () async {
                      final reason = await prompt(c, c.tr('resources.reason'));
                      if (reason == null || reason.isEmpty || !c.mounted) {
                        return;
                      }
                      await request(
                        r.state == 'published'
                            ? RequestBodyKind.deleteRequest
                            : RequestBodyKind.appeal,
                        reason,
                      );
                    },
                  ),
                if (r.state == 'pending' || r.state == 'published')
                  Run(c.tr('resources.withdraw'), () async {
                    if (!await confirm(c, 'resources.confirmWithdraw') ||
                        !mounted) {
                      return;
                    }
                    await api.withdrawResource(
                      id: r.id,
                      idempotencyKey: nonce(),
                      body: ExpectedRevision(expectedRevision: r.revision),
                    );
                    refresh();
                  }),
              ],
            ],
          ),
          for (final file in version.files)
            Tile(
              file.displayName,
              caption: '${file.mimeType} · ${file.sizeBytes} B',
              actions: [
                if (isPreviewableMime(file.mimeType) &&
                    file.sizeBytes <= previewLimit)
                  ExpansionTile(
                    key: ValueKey((file.id, generation)),
                    title: Text(c.tr('resources.files')),
                    children: [
                      ScopedPreview(
                        protectedContent: true,
                        path:
                            '/api/v1/resources/$code/files/${file.id}/preview',
                        mime: file.mimeType,
                        school: r.school,
                        revision: r.revision,
                        display: (bytes, scope) =>
                            MemoryPreview(bytes, file.mimeType, scope: scope),
                      ),
                    ],
                  ),
                Run.export(c.tr('resources.download'), (intent) async {
                  final epoch = session.sessionEpoch, active = generation;
                  final ticket = await api.createResourceFileDownloadTicket(
                    shortCode: code,
                    fileId: file.id,
                    school: r.school,
                  );
                  if (!mounted ||
                      active != generation ||
                      session.sessionEpoch != epoch) {
                    return;
                  }
                  await session.http.download(
                    ticket.downloadPath,
                    file.mimeType,
                    session.files,
                    userAction: intent,
                  );
                }),
              ],
            ),
          if (version.files.length > 1)
            Run.export(c.tr('resources.zip'), (intent) async {
              final active = generation;
              final selection = fitsPackage(version.files)
                  ? version.files
                  : await choosePackageFiles(c, version.files);
              if (!mounted ||
                  active != generation ||
                  selection == null ||
                  selection.isEmpty) {
                return;
              }
              final package = await api.packageResources(
                school: r.school,
                idempotencyKey: nonce(),
                body: PackageInputBody(
                  fileIds: selection.map((f) => f.id).toList(),
                ),
              );
              if (mounted && active == generation) {
                await session.http.download(
                  package.downloadPath,
                  'application/zip',
                  session.files,
                  userAction: intent,
                );
              }
            }),
        ]);
      },
    );
  }
}

Widget assetPicker(
  BuildContext c,
  Map<String, String> files, {
  bool image = false,
  CreateUploadBodyPurpose? purpose,
  int? maxFiles,
  String? label,
}) {
  final s = c.session;
  double? progress;
  return StatefulBuilder(
    builder: (context, set) => StackList([
      for (final entry in files.entries)
        ListTile(
          title: Text(entry.value),
          trailing: IconButton(
            onPressed: () => set(() => files.remove(entry.key)),
            icon: const Icon(Icons.close),
          ),
        ),
      if (progress != null) LinearProgressIndicator(value: progress),
      Run(
        c.tr(label ?? (image ? 'community.image' : 'resources.files')),
        maxFiles != null && files.length >= maxFiles
            ? null
            : () async {
                final epoch = s.sessionEpoch, schoolEpoch = s.schoolEpoch;
                final file = await s.picker.pick(image: image);
                if (file == null ||
                    !context.mounted ||
                    epoch != s.sessionEpoch ||
                    schoolEpoch != s.schoolEpoch) {
                  return;
                }
                try {
                  final id = await s.http.upload(
                    file,
                    purpose ??
                        (image
                            ? CreateUploadBodyPurpose.communityImage
                            : CreateUploadBodyPurpose.resourceFile),
                    schoolSlug: c.school.isEmpty ? null : c.school,
                    progress: (n) {
                      if (context.mounted) set(() => progress = n / file.size);
                    },
                  );
                  if (context.mounted) set(() => files[id] = file.name);
                } finally {
                  if (context.mounted) set(() => progress = null);
                }
              },
      ),
    ]),
  );
}

Widget upload(BuildContext c) {
  final api = c.session.api, school = c.school, code = c.param('code');
  final initialCourse = c.param('course');
  return Load<StatefulWidgetBuilder>(() async {
    var meta = await api.resourceMeta(school: school);
    final r = code.isEmpty
        ? null
        : (await api.myResources(shortCode: code)).items.first;
    final version = r?.version;
    final files = {
      for (final f in version?.files ?? <ResourceFile>[])
        if (f.mediaAssetId != null) f.mediaAssetId!: f.displayName,
    };
    String? category = version?.categoryId,
        course = r?.courseId ?? (initialCourse.isEmpty ? null : initialCourse);
    var title = version?.title ?? '',
        description = version?.description ?? '',
        origin = version?.originKind.value ?? 'original';
    var author = version?.originAuthor ?? '',
        source = version?.originSource ?? '',
        license = version?.originLicense ?? '';
    var access = EditAccess.fromJson(
      version?.access.value ?? r?.access.value ?? 'public',
    );
    var accepted = false;
    var baseId = r?.id;
    var baseRevision = r?.revision;
    Receipt? saved;
    var submitKey = nonce();
    Widget buildForm(BuildContext context, StateSetter set) {
      final uploadLicense = meta.uploadLicense;
      Future<void> submit() async {
        if (course == null || category == null || files.isEmpty) {
          throw const FormatException();
        }
        if (origin == 'original' && (uploadLicense == null || !accepted)) {
          throw const FormatException();
        }
        final body = Edit(
          access: access,
          courseId: course!,
          categoryId: category!,
          title: title,
          description: description,
          originKind: EditOriginKind.fromJson(origin),
          uploadLicenseVersion: origin == 'original'
              ? uploadLicense?.version
              : null,
          uploadLicenseDigest: origin == 'original'
              ? uploadLicense?.digest
              : null,
          originAuthor: origin == 'known' ? author : null,
          originLicense: origin == 'known' ? license : null,
          originSource: origin == 'known' ? source : null,
          mediaAssetIds: files.keys.toList(),
          teacherId: r?.teacherId,
          termId: r?.termId,
          directoryId: r?.directoryId,
          tags: version?.tags,
          attributes: version?.attributes,
        );
        try {
          saved ??= baseId == null
              ? await api.createResource(
                  school: school,
                  idempotencyKey: nonce(),
                  body: body,
                )
              : await api.editResource(
                  id: baseId!,
                  idempotencyKey: nonce(),
                  body: EditInputBody.fromJson({
                    ...body.toJson(),
                    'expected_revision': baseRevision,
                  }),
                );
          if (!context.mounted) return;
          await api.submitResource(
            id: saved!.id,
            idempotencyKey: submitKey,
            body: ExpectedRevision(expectedRevision: saved!.revision),
          );
          if (context.mounted) context.pop();
        } catch (e) {
          if (context.mounted &&
              statusOf(e) == 409 &&
              body.originKind == EditOriginKind.original) {
            // Only a definite conflict permits editing the saved revision again.
            if (saved != null) {
              baseId = saved!.id;
              baseRevision = saved!.revision;
              saved = null;
              submitKey = nonce();
            }
            set(() => accepted = false);
            final fresh = await api.resourceMeta(school: school);
            if (context.mounted) {
              set(() {
                meta = fresh;
                accepted = false;
              });
            }
          }
          rethrow;
        }
      }

      return StackList([
        Input(c.tr('resources.name'), (v) => title = v, initial: title),
        Input(
          c.tr('resources.description'),
          (v) => description = v,
          initial: description,
          multiline: true,
        ),
        Choice(
          c.tr('resources.category'),
          category,
          categories(c, meta),
          (v) => set(() => category = v),
        ),
        Filtered.form(
          (q) => Load(
            () => api.listSchoolCourses(
              school: school,
              q: q.isEmpty ? null : q,
              id: q.isEmpty ? course : null,
            ),
            (page, _) => Choice(c.tr('nav.courses'), course, {
              for (final item in page.items) item.id: item.name,
            }, (v) => set(() => course = v)),
          ),
        ),
        Choice(c.tr('resources.access'), access, {
          for (final a in EditAccess.values) a: c.tr('resources.${a.value}'),
        }, (value) => set(() => access = value)),
        Choice(
          c.tr('resources.origin'),
          origin,
          {
            for (final kind in EditOriginKind.values)
              kind.value: c.tr('resources.${kind.value}'),
          },
          (v) => set(() {
            origin = v;
            accepted = false;
          }),
        ),
        if (origin == 'original')
          if (uploadLicense == null)
            Text(c.tr('resources.uploadLicenseUnavailable'))
          else ...[
            ListTile(
              title: Text(c.tr('legal.readFull')),
              subtitle: Text(
                c.tr('consent.version', {'version': uploadLicense.version}),
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () =>
                  c.visit('legalReading', {'slug': uploadLicense.slug}),
            ),
            CheckboxListTile(
              value: accepted,
              onChanged: (value) => set(() => accepted = value == true),
              title: Text(
                c.tr('consent.agree', {
                  'name': c.tr('resources.uploadLicense'),
                }),
              ),
            ),
          ],
        if (origin == 'known') ...[
          Input(c.tr('resources.author'), (v) => author = v, initial: author),
          Input(c.tr('resources.source'), (v) => source = v, initial: source),
          Input(
            c.tr('resources.license'),
            (v) => license = v,
            initial: license,
          ),
        ],
        assetPicker(c, files),
        Run(
          c.tr('common.submit'),
          origin == 'original' && (uploadLicense == null || !accepted)
              ? null
              : submit,
          filled: true,
        ),
      ]);
    }

    return buildForm;
  }, (builder, _) => StatefulBuilder(builder: builder));
}

bool fitsPackage(Iterable<ResourceFile> files) =>
    files.length <= 50 &&
    files.fold<int>(0, (n, f) => n + f.sizeBytes) <= 2 * 1024 * 1024 * 1024;

Future<List<ResourceFile>?> choosePackageFiles(
  BuildContext c,
  List<ResourceFile> files,
) {
  final selected = <ResourceFile>{};
  return showDialog<List<ResourceFile>>(
    context: c,
    builder: (d) => StatefulBuilder(
      builder: (d, set) => AlertDialog(
        title: Text(d.tr('resources.zip')),
        content: SizedBox(
          width: double.maxFinite,
          height: MediaQuery.sizeOf(d).height * .5,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(d.tr('resources.selectBatches')),
              Flexible(
                child: ListView.builder(
                  itemCount: files.length,
                  itemBuilder: (_, index) {
                    final f = files[index];
                    final checked = selected.contains(f);
                    return CheckboxListTile(
                      value: checked,
                      title: Text(f.displayName),
                      subtitle: Text('${f.sizeBytes} B'),
                      onChanged: !checked && !fitsPackage([...selected, f])
                          ? null
                          : (on) => set(() {
                              if (on == true) {
                                selected.add(f);
                              } else {
                                selected.remove(f);
                              }
                            }),
                    );
                  },
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(d),
            child: Text(d.tr('common.cancel')),
          ),
          FilledButton(
            onPressed: selected.isEmpty
                ? null
                : () => Navigator.pop(d, selected.toList()),
            child: Text(d.tr('resources.download')),
          ),
        ],
      ),
    ),
  );
}
