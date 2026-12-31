import 'dart:convert';
import 'dart:typed_data';

import '../../core/ui.dart';
import '../catalog/catalog.dart';

Future<List<FavoriteFolder>> folders(ApiClient api) async {
  final rows = <FavoriteFolder>[];
  final cursors = <String>{};
  String? cursor;
  do {
    final page = await api.listFavoriteFolders(cursor: cursor);
    rows.addAll(page.items);
    cursor = page.nextCursor;
    if (cursor != null && !cursors.add(cursor)) throw const FormatException();
  } while (cursor?.isNotEmpty ?? false);
  return rows;
}

String _folderName(BuildContext c, FavoriteFolder folder) =>
    folder.isDefault ? c.tr('favorites.default') : folder.name;

(ShIconName, ShTile) favoriteIcon(FavoriteItemTargetKind kind) =>
    switch (kind) {
      FavoriteItemTargetKind.course => (ShIconName.bookOpen, ShTile.blue),
      FavoriteItemTargetKind.teacher => (
        ShIconName.graduationCap,
        ShTile.purple,
      ),
      FavoriteItemTargetKind.resource => (ShIconName.fileText, ShTile.orange),
      FavoriteItemTargetKind.wiki => (ShIconName.bookOpen, ShTile.green),
      FavoriteItemTargetKind.post => (ShIconName.messagesSquare, ShTile.pink),
      FavoriteItemTargetKind.review => (ShIconName.star, ShTile.indigo),
    };

String _kindName(BuildContext c, String kind) =>
    c.tr(kind == 'review' ? 'browse.reviews' : 'search.kinds.$kind');

Future<String?> _pickFolder(
  BuildContext c,
  List<FavoriteFolder> list, {
  String? current,
  bool remove = false,
}) {
  final session = c.session;
  final generation = session.accountGeneration;
  return showModalBottomSheet<String>(
    context: c,
    useSafeArea: true,
    isScrollControlled: true,
    builder: (sheet) => ValueListenableBuilder(
      valueListenable: session.sensitive,
      builder: (sheet, _, _) {
        if (generation != session.accountGeneration || !session.member) {
          return const SizedBox.shrink();
        }
        return FractionallySizedBox(
          heightFactor: .75,
          child: Column(
            children: [
              ListTile(
                title: Text(sheet.tr('favorites.move')),
                trailing: IconButton(
                  tooltip: sheet.tr('common.cancel'),
                  icon: const ShIcon(ShIconName.x),
                  onPressed: () => Navigator.of(sheet).pop(),
                ),
              ),
              Expanded(
                child: ListView.builder(
                  itemCount: list.length,
                  itemBuilder: (context, index) {
                    final folder = list[index];
                    return ListTile(
                      leading: const ShIcon(ShIconName.folderOpen),
                      title: Text(_folderName(context, folder)),
                      trailing: current == folder.id
                          ? const ShIcon(ShIconName.check)
                          : null,
                      onTap: () => Navigator.of(sheet).pop(folder.id),
                    );
                  },
                ),
              ),
              if (remove)
                ListTile(
                  leading: const ShIcon(ShIconName.bookmark),
                  title: Text(sheet.tr('favorites.remove')),
                  onTap: () => Navigator.of(sheet).pop(''),
                ),
            ],
          ),
        );
      },
    ),
  );
}

Future<void> _change(
  ApiClient api,
  String kind,
  String id,
  String folder,
) async {
  if (folder.isEmpty) {
    await api.removeFavoriteTarget(
      idempotencyKey: nonce(),
      body: FavoriteTarget(
        targetId: id,
        targetKind: FavoriteTargetTargetKind.fromJson(kind),
      ),
    );
  } else {
    await api.setFavoriteTarget(
      idempotencyKey: nonce(),
      body: SetFavoriteInputBody(
        folderId: folder,
        targetId: id,
        targetKind: SetFavoriteInputBodyTargetKind.fromJson(kind),
      ),
    );
  }
}

Widget favorite(
  BuildContext c,
  String kind,
  String id, {
  bool compact = false,
}) => Run(
  c.tr('favorites.add'),
  c.session.closing
      ? null
      : () async {
          final s = c.session, generation = s.accountGeneration;
          bool current() =>
              c.mounted &&
              s.foreground.value &&
              s.member &&
              !s.closing &&
              s.accountGeneration == generation &&
              s.capabilities.contains('favorites');
          final (list, state) = await (
            folders(s.api),
            s.api.listFavoriteItems(
              kind: ListFavoriteItemsKind.fromJson(kind),
              targetIds: id,
              limit: 1,
            ),
          ).wait;
          if (!c.mounted || !current()) return;
          final saved = state.items
              .where((r) => r.targetId == id && r.targetKind.value == kind)
              .firstOrNull;
          final folder = await _pickFolder(
            c,
            list,
            current: saved?.folderId,
            remove: saved != null,
          );
          if (folder == null || folder == saved?.folderId || !current()) return;
          await _change(s.api, kind, id, folder);
          if (c.mounted && current()) {
            c.toast(folder.isEmpty ? 'favorites.remove' : 'favorites.saved');
          }
        },
  icon: compact ? ShIconName.bookmark : null,
);

Widget favorites(BuildContext c) =>
    const ScopedRouteContent<void>('favorites', _Favorites());

class _Favorites extends StatefulWidget {
  const _Favorites();
  @override
  State<_Favorites> createState() => _FavoritesState();
}

class _FavoritesState extends State<_Favorites> {
  late final s = context.session;
  late final generation = s.accountGeneration;
  final selected = <String>{};
  final input = TextEditingController();
  String? destination;
  String folderId = '', kind = '', query = '';
  ListFavoriteItemsSort sort = ListFavoriteItemsSort.newest;
  bool writing = false;
  int serial = 0;

  bool get active =>
      mounted &&
      s.foreground.value &&
      s.accountGeneration == generation &&
      s.member &&
      s.capabilities.contains('favorites');
  bool get writable => active && !s.closing;

  @override
  void dispose() {
    input.dispose();
    super.dispose();
  }

  void clear() {
    selected.clear();
    destination = null;
  }

  void apply(VoidCallback change) {
    if (writing || !active) return;
    setState(() {
      clear();
      change();
      serial++;
    });
  }

  Future<void> write(
    Future<void> Function() send, {
    VoidCallback? reload,
  }) async {
    if (writing || !writable) return;
    setState(() => writing = true);
    try {
      await send();
      if (!active) return;
      clear();
      serial++;
      reload?.call();
    } catch (e) {
      if (active && (statusOf(e) == 409 || statusOf(e) == 404)) {
        clear();
        serial++;
        reload?.call();
      }
      rethrow;
    } finally {
      if (mounted) setState(() => writing = false);
    }
  }

  Future<void> edit(VoidCallback reload, [FavoriteFolder? folder]) async {
    if (!writable || writing || folder?.isDefault == true) return;
    final name = await prompt(
      context,
      context.tr('favorites.name'),
      initial: folder?.name ?? '',
    );
    if (name == null || !writable) return;
    // PostgreSQL normalizes the name to NFC before applying the 20-code-point limit.
    if (name.isEmpty || name.characters.length > 20 || name.runes.length > 80) {
      throw const FormatException();
    }
    await write(() async {
      if (folder == null) {
        final created = await s.api.createFavoriteFolder(
          idempotencyKey: nonce(),
          body: FavoriteFolderFields(name: name),
        );
        if (active) folderId = created.id;
      } else {
        await s.api.editFavoriteFolder(
          idempotencyKey: nonce(),
          id: folder.id,
          body: EditFavoriteFolderRequest(
            name: name,
            expectedRevision: folder.revision,
          ),
        );
      }
    }, reload: reload);
  }

  Future<void> move(List<String> ids, String folder) async {
    if (ids.isEmpty || ids.length > 100 || folder.isEmpty) return;
    await write(() async {
      await s.api.batchMoveFavoriteItems(
        idempotencyKey: nonce(),
        body: FavoriteMove(itemIds: ids, folderId: folder),
      );
    });
  }

  Future<void> changeItem(
    FavoriteItem item,
    List<FavoriteFolder> list, {
    bool remove = false,
  }) async {
    final target = remove
        ? (await confirm(context, 'favorites.remove') ? '' : null)
        : await _pickFolder(context, list, current: item.folderId);
    if (target == null || !writable || target == item.folderId) return;
    if (item.available || remove) {
      await write(
        () => _change(s.api, item.targetKind.value, item.targetId, target),
      );
    } else {
      await move([item.id], target);
    }
  }

  @override
  Widget build(BuildContext c) => Load.sliver(() => folders(s.api), (
    list,
    reload,
  ) {
    final folder = list.where((f) => f.id == folderId).firstOrNull;
    final selectedKind = kind.isEmpty
        ? null
        : ListFavoriteItemsKind.fromJson(kind);
    final order = sort, search = query;
    return slivers([
      box(
        Padding(
          padding: const EdgeInsets.all(16),
          child: StackList([
            Wrap(
              children: [
                Run.export(c.tr('favorites.export'), (intent) async {
                  final bytes = await exportAllFavorites(
                    s.api,
                    active: () => active && intent.available,
                  );
                  if (!active || !intent.available) return;
                  await s.files.open(
                    Stream.value(bytes),
                    'application/json',
                    userAction: intent,
                    purpose: DeliveryPurpose.explicitExport,
                  );
                }),
                if (writable)
                  Run(
                    c.tr('favorites.create'),
                    writing ? null : () => edit(reload),
                    filled: true,
                  ),
              ],
            ),
            ShPillBar(
              {
                '': c.tr('common.all'),
                for (final f in list) f.id: _folderName(c, f),
              },
              folder?.id ?? '',
              (v) => apply(() => folderId = v),
            ),
            if (folder != null && !folder.isDefault && writable)
              Wrap(
                children: [
                  Run(
                    c.tr('favorites.rename'),
                    writing ? null : () => edit(reload, folder),
                  ),
                  Run(
                    c.tr('favorites.delete'),
                    writing
                        ? null
                        : () async {
                            if (!await confirm(c, 'favorites.migrate')) return;
                            await write(() async {
                              await s.api.deleteFavoriteFolder(
                                idempotencyKey: nonce(),
                                id: folder.id,
                                body: ExpectedRevision(
                                  expectedRevision: folder.revision,
                                ),
                              );
                              if (active) folderId = '';
                            }, reload: reload);
                          },
                  ),
                ],
              ),
            ShPillBar(
              {
                '': c.tr('common.all'),
                for (final k in ListFavoriteItemsKind.values)
                  k.value: _kindName(c, k.value),
              },
              kind,
              (v) => apply(() => kind = v),
            ),
            TextFormField(
              controller: input,
              enabled: !writing,
              maxLength: 150,
              textInputAction: TextInputAction.search,
              decoration: InputDecoration(
                floatingLabelBehavior: FloatingLabelBehavior.auto,
                labelText: c.tr('common.search'),
                suffixIcon: IconButton(
                  tooltip: c.tr('common.search'),
                  icon: const ShIcon(ShIconName.search),
                  onPressed: writing
                      ? null
                      : () => apply(() => query = input.text.trim()),
                ),
              ),
              onFieldSubmitted: (text) => apply(() => query = text.trim()),
            ),
            Choice(c.tr('browse.sort'), sort, {
              ListFavoriteItemsSort.newest: c.tr('favorites.newest'),
              ListFavoriteItemsSort.name2: c.tr('resources.name'),
            }, (v) => apply(() => sort = v)),
            if (selected.isNotEmpty && writable)
              Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Choice<String>(c.tr('favorites.move'), destination, {
                    for (final f in list)
                      if (f.id != folder?.id) f.id: _folderName(c, f),
                  }, (v) => setState(() => destination = v)),
                  Wrap(
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(
                        '${selected.length} / 100',
                        textDirection: TextDirection.ltr,
                      ),
                      Run(
                        c.tr('favorites.move'),
                        writing || destination == null
                            ? null
                            : () => move(selected.toList(), destination!),
                      ),
                      Run(
                        c.tr('favorites.remove'),
                        writing
                            ? null
                            : () async {
                                final ids = selected.toList();
                                if (!await confirm(c, 'favorites.remove')) {
                                  return;
                                }
                                await write(() async {
                                  await s.api.batchRemoveFavoriteItems(
                                    idempotencyKey: nonce(),
                                    body: FavoriteSelection(itemIds: ids),
                                  );
                                });
                              },
                      ),
                      TextButton(
                        onPressed: writing ? null : () => setState(clear),
                        child: Text(c.tr('common.cancel')),
                      ),
                    ],
                  ),
                ],
              ),
          ]),
        ),
      ),
      Pages<FavoriteItem>(
        (cursor) async {
          final page = await s.api.listFavoriteItems(
            folderId: folder?.id,
            cursor: cursor,
            kind: selectedKind,
            sort: order,
            q: search.isEmpty ? null : search,
          );
          return (items: page.items, next: page.nextCursor);
        },
        (item, _) {
          final checked = selected.contains(item.id);
          final type = item.targetKind.value;
          final route = targetPage(type);
          final linked =
              item.available &&
              route != null &&
              c.allowed(route) &&
              shortCodePattern.hasMatch(item.targetCode) &&
              schoolSlugPattern.hasMatch(item.schoolSlug);
          final title =
              item.titleSnapshot.isEmpty || (type == 'wiki' && !linked)
              ? c.tr('favorites.unavailable')
              : item.titleSnapshot;
          final icon = favoriteIcon(item.targetKind);
          return Tile(
            title,
            leading: ShIconTile(icon.$1, tone: icon.$2),
            caption: [
              _kindName(c, type),
              if (!item.available)
                c.tr('favorites.unavailable')
              else if (item.schoolSlug != s.http.school)
                ...s.schools
                    .where((school) => school.slug == item.schoolSlug)
                    .map((school) => school.name),
            ].join(' · '),
            onTap: linked && !writing
                ? () => openTarget(c, type, item.targetCode, item.schoolSlug)
                : null,
            menu: !writable
                ? null
                : Checkbox(
                    semanticLabel: title,
                    value: checked,
                    onChanged: writing || (!checked && selected.length >= 100)
                        ? null
                        : (v) => setState(() {
                            if (v == true) {
                              if (selected.length < 100) selected.add(item.id);
                            } else {
                              selected.remove(item.id);
                              if (selected.isEmpty) destination = null;
                            }
                          }),
                  ),
            actions: [
              if (writable) ...[
                Run(
                  c.tr('common.refresh'),
                  writing
                      ? null
                      : () => write(() async {
                          await s.api.refreshFavoriteItem(
                            id: item.id,
                            idempotencyKey: nonce(),
                          );
                        }),
                ),
                Run(
                  c.tr('favorites.move'),
                  writing ? null : () => changeItem(item, list),
                ),
                Run(
                  c.tr('favorites.remove'),
                  writing ? null : () => changeItem(item, list, remove: true),
                ),
              ],
            ],
          );
        },
        emptyBuilder: (context) {
          final filtered =
              folder != null || selectedKind != null || search.isNotEmpty;
          return ShEmptyState(
            [
              if (folder != null) _folderName(context, folder),
              context.tr(
                search.isEmpty ? 'common.empty' : 'common.noOptionMatch',
              ),
            ].join(' · '),
            icon: ShIconName.bookmark,
            action: filtered
                ? TextButton(
                    onPressed: () => apply(() {
                      input.clear();
                      folderId = kind = query = '';
                    }),
                    child: Text(context.tr('common.clearFilters')),
                  )
                : c.enabled('courses')
                ? TextButton(
                    onPressed: () => context.visit('courses'),
                    child: Text(context.tr('academic.subject.browseCourses')),
                  )
                : null,
          );
        },
        key: ValueKey(serial),
      ),
    ]);
  });
}

Future<Uint8List> exportAllFavorites(
  ApiClient api, {
  bool Function()? active,
}) async {
  final items = BytesBuilder(copy: false);
  var hasItems = false;
  final folders = <String, ExportedFavoriteFolder>{};
  final cursors = <String>{};
  DateTime? exportedAt;
  String? after;
  do {
    if (active?.call() == false) throw StateError('Expired export');
    final page = await api.exportFavorites(afterId: after, limit: 100);
    if (page.deliveryPurpose != DeliveryPurpose.explicitExport) {
      throw const FormatException();
    }
    exportedAt ??= page.exportedAt;
    for (final folder in page.folders) {
      folders[folder.id] = folder;
    }
    for (final item in page.items) {
      if (hasItems) items.addByte(44);
      hasItems = true;
      items.add(utf8.encode(jsonEncode(item)));
    }
    after = page.nextAfterId;
    if (after != null && !cursors.add(after)) throw const FormatException();
  } while (after != null && after.isNotEmpty);
  if (active?.call() == false) throw StateError('Expired export');
  final output = BytesBuilder(copy: false)
    ..add(
      utf8.encode(
        '{"exported_at":${jsonEncode(exportedAt.toIso8601String())},"folders":${jsonEncode(folders.values.toList())},"items":[',
      ),
    )
    ..add(items.takeBytes())
    ..add(utf8.encode(']}'));
  return output.takeBytes();
}
