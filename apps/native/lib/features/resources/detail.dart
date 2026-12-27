part of 'resources.dart';

bool _locked(Resource r) =>
    r.entitlement?.unlocked == false && r.entitlement?.coveredByPlan != true;
bool _deliverable(Resource r) =>
    r.state == 'published' && r.version.state == 'published';
bool _editable(Resource r) =>
    r.mine &&
    const {'draft', 'published'}.contains(r.state) &&
    r.version.state != 'pending';
String _stateKey(Resource r) =>
    'resources.${r.state == 'draft' && r.version.state == 'rejected' ? 'rejected' : r.state}';

Future<Resource> _mine(ApiClient api, String code, String school) async {
  final rows = await api.myResources(shortCode: code);
  final row = rows.items
      .where(
        (r) =>
            r.shortCode == code &&
            r.mine &&
            (school.isEmpty || r.school == school),
      )
      .firstOrNull;
  if (row == null) throw const FormatException();
  return row;
}

Future<void> _request(
  BuildContext c,
  Resource r,
  RequestBodyKind kind,
  String reason, [
  String? category,
]) async {
  final session = c.session,
      scope = session.captureRead(r.school, r.id, r.revision);
  if (reason.trim().isEmpty || reason.runes.length > 500) {
    throw const FormatException();
  }
  final receipt = await session.api.requestResource(
    id: r.id,
    idempotencyKey: nonce(),
    body: RequestBody(kind: kind, reason: reason.trim(), category: category),
  );
  if (c.mounted && session.accepts(scope)) {
    await showTaskReceipt(c, receipt.taskId);
  }
}

(String, String) _withdrawal(Resource r) {
  if (r.state == 'pending') {
    return ('resources.withdraw', 'resources.confirmWithdrawSubmission');
  }
  if (r.version.state == 'pending') {
    return ('resources.withdrawEdit', 'resources.confirmWithdrawEdit');
  }
  if (r.version.state == 'draft') {
    return (
      'resources.withdrawWithDraft',
      'resources.confirmWithdrawWithDraft',
    );
  }
  return ('resources.withdrawPublication', 'resources.confirmWithdraw');
}

Future<bool> _confirmChange(
  BuildContext c,
  Resource r, {
  bool remove = false,
}) async {
  final key = remove ? 'resources.confirmDelete' : _withdrawal(r).$2;
  final detail = r.state == 'published' && r.version.state == 'rejected'
      ? 'resources.confirmWithdrawRejectedEditDetail'
      : '${key}Detail';
  return await showDialog<bool>(
        context: c,
        builder: (d) => AlertDialog(
          scrollable: true,
          title: Text(d.tr(key)),
          content: Text(
            remove ? r.version.title : d.tr(detail, {'title': r.version.title}),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(d, false),
              child: Text(d.tr('common.cancel')),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(d, true),
              child: Text(d.tr('common.confirm')),
            ),
          ],
        ),
      ) ??
      false;
}

List<Widget> _ownerActions(
  BuildContext c,
  Resource r,
  VoidCallback refresh, {
  required VoidCallback onDelete,
}) {
  final session = c.session, api = session.api;
  Future<void> change(bool remove) async {
    final scope = session.captureRead(r.school, r.id, r.revision);
    if (!await _confirmChange(c, r, remove: remove) ||
        !c.mounted ||
        !session.accepts(scope)) {
      return;
    }
    final expected = ExpectedRevision(expectedRevision: r.revision);
    try {
      if (remove) {
        await api.deleteResource(
          id: r.id,
          idempotencyKey: nonce(),
          body: expected,
        );
      } else {
        await api.withdrawResource(
          id: r.id,
          idempotencyKey: nonce(),
          body: expected,
        );
      }
      if (c.mounted && session.accepts(scope)) (remove ? onDelete : refresh)();
    } catch (e) {
      if (statusOf(e) == 409 && c.mounted) refresh();
      rethrow;
    }
  }

  return [
    if (!session.closing && _editable(r))
      Run(c.tr('resources.edit'), () async {
        await c.push<void>(
          c.route('upload', {'code': r.shortCode, 'school': r.school}),
        );
        if (c.mounted) refresh();
      }),
    if (r.state == 'draft') Run(c.tr('resources.delete'), () => change(true)),
    if (r.state == 'published' || r.state == 'pending')
      Run(c.tr(_withdrawal(r).$1), () => change(false)),
    if (const {'hidden', 'removed'}.contains(r.state))
      Run(c.tr('resources.appeal'), () async {
        final reason = await prompt(c, c.tr('resources.reason'));
        if (reason == null || !c.mounted) return;
        await _request(c, r, RequestBodyKind.appeal, reason);
      }),
  ];
}

bool validPackage(List<ResourceFile> files) =>
    files.isNotEmpty &&
    fitsPackage(files) &&
    files.every((f) => f.id.isNotEmpty) &&
    files.map((f) => f.id).toSet().length == files.length;

void _checkTicket(String path, String expected) {
  final uri = Uri.tryParse(path);
  if (uri == null ||
      uri.path != expected ||
      uri.hasScheme ||
      uri.hasAuthority ||
      uri.hasFragment ||
      uri.queryParametersAll.length != 1 ||
      uri.queryParametersAll['ticket']?.length != 1 ||
      uri.queryParameters['ticket']?.isNotEmpty != true) {
    throw const FormatException();
  }
}

Future<void> _package(
  BuildContext c,
  String school,
  List<ResourceFile> files,
  UserExport intent,
) async {
  if (!validPackage(files)) throw const FormatException();
  final session = c.session;
  final scope = session.captureRead(school, 'package', 0);
  final result = await session.api.packageResources(
    school: school,
    idempotencyKey: nonce(),
    body: PackageInputBody(fileIds: files.map((file) => file.id).toList()),
  );
  if (!c.mounted || !session.accepts(scope) || !intent.available) return;
  _checkTicket(
    result.downloadPath,
    '/api/v1/schools/$school/resources/packages/${result.id}/download',
  );
  await session.http.download(
    result.downloadPath,
    'application/zip',
    session.files,
    userAction: intent,
  );
}

class ResourceScreen extends StatefulWidget {
  const ResourceScreen({super.key});
  @override
  State<ResourceScreen> createState() => _ResourceState();
}

class _ResourceState extends State<ResourceScreen> {
  late final session = context.session;
  int generation = 0;
  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(clear);
  }

  void clear() {
    if (mounted) setState(() => generation++);
  }

  @override
  void dispose() {
    session.sensitive.removeListener(clear);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final c = context,
        code = c.param('code'),
        school = c.school,
        mine = c.param('mine') == '1';
    return Load<Resource>(
      key: ValueKey((code, school, mine)),
      protectedContent: false,
      () async {
        if (mine) return _mine(session.api, code, school);
        final row = await session.api.resourceDetail(
          id: code,
          school: school.isEmpty ? null : school,
        );
        if (row.shortCode != code ||
            (school.isNotEmpty && row.school != school)) {
          throw const FormatException();
        }
        return row;
      },
      (r, refresh) {
        final v = r.version;
        final actions = [
          if (r.state == 'published' &&
              c.allowed('favorites') &&
              !session.closing)
            favorite(c, 'resource', r.id),
          if (!r.mine && r.state == 'published')
            report(
              c,
              (category, reason) =>
                  _request(c, r, RequestBodyKind.report, reason, category),
              label: 'resources.report',
            ),
          if (r.mine && r.state == 'published')
            Run(c.tr('resources.delete_request'), () async {
              final reason = await prompt(c, c.tr('resources.reason'));
              if (reason != null && c.mounted) {
                await _request(c, r, RequestBodyKind.deleteRequest, reason);
              }
            }),
          if (r.mine && mine) ...[
            ..._ownerActions(c, r, refresh, onDelete: () => c.pop()),
            if (r.state == 'published' && !_deliverable(r))
              Run(c.tr('resources.published'), () async {
                await c.push<void>(
                  c.route('resource', {'school': r.school, 'code': code}),
                );
              }),
          ] else if (r.mine) ...[
            Run(c.tr('resources.mine'), () async {
              await c.push<void>(
                c.route('resource', {
                  'school': r.school,
                  'code': code,
                  'mine': '1',
                }),
              );
              refresh();
            }),
            if (!session.closing)
              Run(c.tr('resources.edit'), () async {
                await c.push<void>(
                  c.route('upload', {'school': r.school, 'code': code}),
                );
                refresh();
              }),
          ],
        ];
        return StackList([
          for (final ext in c.extensions)
            ?ext.resourceBannerBuilder?.call(c, r, refresh),
          Tile(
            v.title,
            caption: [
              [
                r.courseName,
                r.uploader ?? c.tr('common.unknown'),
                ...?v.tags,
              ].join(' · '),
              if (mine) '${c.tr(_stateKey(r))} · ${v.versionNo}',
              ?v.decisionReason,
              ?v.description,
              [
                c.tr('resources.${v.originKind.value}'),
                ?v.originAuthor,
                ?v.originSource,
                ?v.originLicense,
              ].join(' · '),
            ].join('\n'),
            menu: moderationMenu(c, r, refresh),
            actions: actions,
          ),
          if (_locked(r)) ...[
            Text(c.tr('error.entitlement_required')),
            TextButton(onPressed: refresh, child: Text(c.tr('common.refresh'))),
          ] else if (_deliverable(r) && v.files.isNotEmpty)
            _Files(r, key: ValueKey((r.id, v.id, r.revision, generation)))
          else
            for (final file in v.files)
              Tile(
                file.displayName,
                caption: '${file.mimeType} · ${file.sizeBytes} B',
              ),
        ]);
      },
    );
  }
}

class _Files extends StatefulWidget {
  const _Files(this.row, {super.key});
  final Resource row;
  @override
  State<_Files> createState() => _FilesState();
}

class _FilesState extends State<_Files> {
  int index = 0;
  @override
  Widget build(BuildContext c) {
    final r = widget.row,
        files = r.version.files,
        file = files[index],
        session = c.session;
    final path = '/api/v1/resources/${r.shortCode}/files/${file.id}';
    return StackList([
      if (files.length > 1)
        Choice<int>(c.tr('resources.files'), index, {
          for (final (i, item) in files.indexed) i: item.displayName,
        }, (value) => setState(() => index = value)),
      Tile(
        file.displayName,
        caption: '${file.mimeType} · ${file.sizeBytes} B',
        actions: [
          if (isPreviewableMime(file.mimeType) &&
              file.sizeBytes > 0 &&
              file.sizeBytes <= previewLimit)
            ExpansionTile(
              key: ValueKey(file.id),
              title: Text(c.tr('resources.preview')),
              children: [
                ScopedPreview(
                  protectedContent: true,
                  path: '$path/preview',
                  mime: file.mimeType,
                  school: r.school,
                  revision: (r.revision, r.version.id),
                  display: (bytes, scope) =>
                      _filePreview(bytes, file.mimeType, scope),
                ),
              ],
            )
          else
            Text(c.tr('resources.downloadOnly')),
          if (!TemporaryFiles.formats.containsKey(file.mimeType))
            Run.export(
              c.tr('resources.zip'),
              (intent) => _package(c, r.school, [file], intent),
            )
          else
            Run.export(c.tr('resources.download'), (intent) async {
              final scope = session.captureRead(r.school, file.id, r.revision);
              final ticket = await session.api.createResourceFileDownloadTicket(
                shortCode: r.shortCode,
                fileId: file.id,
                school: r.school,
              );
              if (!mounted || !session.accepts(scope) || !intent.available) {
                return;
              }
              _checkTicket(ticket.downloadPath, '$path/download');
              await session.http.download(
                ticket.downloadPath,
                file.mimeType,
                session.files,
                userAction: intent,
              );
            }, key: ValueKey('${file.id}-download')),
        ],
      ),
      if (files.length > 1)
        Run.export(c.tr('resources.zip'), (intent) async {
          final selection = await choosePackageFiles(c, files);
          if (!c.mounted ||
              !intent.available ||
              selection == null ||
              selection.isEmpty) {
            return;
          }
          await _package(c, r.school, selection, intent);
        }),
    ]);
  }
}

// Bound the text layout per page. Never hand a partial UTF-8 character to
// MemoryPreview, or duplicate the whole document in a second decoded string.
Widget _filePreview(Uint8List bytes, String mime, ReadScope scope) {
  const chunk = 16 * 1024;
  if (!mime.startsWith('text/') || bytes.length <= chunk) {
    return MemoryPreview(bytes, mime, scope: scope);
  }
  final count = (bytes.length + chunk - 1) ~/ chunk;
  int boundary(int i) {
    final offset = i * chunk;
    if (offset >= bytes.length) return bytes.length;
    var index = offset;
    while (index > 0 && index > offset - 3 && (bytes[index] & 0xc0) == 0x80) {
      index--;
    }
    return index;
  }

  var page = 0;
  return StatefulBuilder(
    builder: (c, set) => StackList([
      Wrap(
        alignment: WrapAlignment.center,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          TextButton(
            onPressed: page == 0 ? null : () => set(() => page--),
            child: Text(c.tr('common.back')),
          ),
          Text('${page + 1} / $count'),
          TextButton(
            onPressed: page + 1 == count ? null : () => set(() => page++),
            child: Text(c.tr('common.next')),
          ),
        ],
      ),
      SizedBox(
        height: 320,
        child: SingleChildScrollView(
          key: ValueKey(page),
          child: MemoryPreview(
            Uint8List.sublistView(bytes, boundary(page), boundary(page + 1)),
            mime,
            scope: scope,
          ),
        ),
      ),
    ]),
  );
}
