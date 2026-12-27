import 'dart:convert';
import 'dart:typed_data';

import '../../core/ui.dart';
import '../catalog/catalog.dart';

Future<List<FavoriteFolder>> folders(ApiClient api) async {
  final rows = <FavoriteFolder>[];
  String? cursor;
  do {
    final page = await api.listFavoriteFolders(cursor: cursor);
    rows.addAll(page.items);
    cursor = page.nextCursor;
  } while (cursor?.isNotEmpty ?? false);
  return rows;
}

String _folderName(BuildContext c, FavoriteFolder folder) =>
    folder.isDefault ? c.tr('favorites.default') : folder.name;

Widget favorite(BuildContext c, String kind, String id) =>
    Run(c.tr('favorites.add'), () async {
      final api = c.session.api;
      final list = await folders(api);
      if (!c.mounted) return;
      await panel(
        c,
        c.tr('favorites.move'),
        Builder(
          builder: (context) => StackList([
            for (final folder in list)
              Run(_folderName(context, folder), () async {
                await api.setFavoriteTarget(
                  idempotencyKey: nonce(),
                  body: SetFavoriteInputBody(
                    folderId: folder.id,
                    targetId: id,
                    targetKind: SetFavoriteInputBodyTargetKind.fromJson(kind),
                  ),
                );
                if (context.mounted) context.pop();
              }),
            Run(c.tr('favorites.remove'), () async {
              await api.removeFavoriteTarget(
                idempotencyKey: nonce(),
                body: FavoriteTarget(
                  targetId: id,
                  targetKind: FavoriteTargetTargetKind.fromJson(kind),
                ),
              );
              if (context.mounted) context.pop();
            }),
          ]),
        ),
      );
    });

Widget favorites(BuildContext c) {
  final api = c.session.api;
  return Load.sliver(() => folders(api), (list, reload) {
    FavoriteFolder? current = list.firstOrNull;
    final selected = <String>{};
    String? destination;
    return StatefulBuilder(
      builder: (context, set) {
        final folder = current;
        return slivers([
          box(
            StackList([
              Run.export(c.tr('favorites.export'), (intent) async {
                final session = c.session,
                    epoch = session.sessionEpoch,
                    generation = session.sensitive.value;
                final export = await exportAllFavorites(api);
                if (!c.mounted ||
                    epoch != session.sessionEpoch ||
                    generation != session.sensitive.value) {
                  return;
                }
                await session.files.open(
                  Stream.value(export),
                  'application/json',
                  userAction: intent,
                  purpose: DeliveryPurpose.explicitExport,
                );
              }),
              Run(c.tr('favorites.create'), () async {
                final name = await prompt(c, c.tr('favorites.name'));
                if (name == null || !c.mounted) return;
                await api.createFavoriteFolder(
                  idempotencyKey: nonce(),
                  body: FavoriteFolderFields(name: name),
                );
                reload();
              }, filled: true),
              if (folder != null) ...[
                Choice(
                  c.tr('favorites.title'),
                  folder,
                  {for (final f in list) f: _folderName(context, f)},
                  (v) => set(() {
                    current = v;
                    selected.clear();
                    destination = null;
                  }),
                ),
                Wrap(
                  children: [
                    if (!folder.isDefault) ...[
                      Run(c.tr('favorites.rename'), () async {
                        final name = await prompt(
                          c,
                          c.tr('favorites.name'),
                          initial: folder.name,
                        );
                        if (name == null || !c.mounted) return;
                        await api.editFavoriteFolder(
                          idempotencyKey: nonce(),
                          id: folder.id,
                          body: EditFavoriteFolderRequest(
                            name: name,
                            expectedRevision: folder.revision,
                          ),
                        );
                        reload();
                      }),
                      Run(c.tr('favorites.delete'), () async {
                        if (!await confirm(c, 'favorites.delete') ||
                            !c.mounted) {
                          return;
                        }
                        await api.deleteFavoriteFolder(
                          idempotencyKey: nonce(),
                          id: folder.id,
                          body: ExpectedRevision(
                            expectedRevision: folder.revision,
                          ),
                        );
                        reload();
                      }),
                    ],
                  ],
                ),
                if (selected.isNotEmpty) ...[
                  Choice(c.tr('favorites.move'), destination, {
                    for (final f in list)
                      if (f != folder) f.id: _folderName(context, f),
                  }, (v) => set(() => destination = v)),
                  Wrap(
                    children: [
                      Run(
                        c.tr('favorites.move'),
                        destination == null
                            ? null
                            : () async {
                                await api.batchMoveFavoriteItems(
                                  idempotencyKey: nonce(),
                                  body: FavoriteMove(
                                    itemIds: selected.toList(),
                                    folderId: destination!,
                                  ),
                                );
                                reload();
                              },
                      ),
                      Run(c.tr('favorites.remove'), () async {
                        if (!await confirm(c, 'favorites.remove') ||
                            !c.mounted) {
                          return;
                        }
                        await api.batchRemoveFavoriteItems(
                          idempotencyKey: nonce(),
                          body: FavoriteSelection(itemIds: selected.toList()),
                        );
                        reload();
                      }),
                    ],
                  ),
                ],
              ],
            ]),
          ),
          if (folder != null)
            Pages<FavoriteItem>(
              (cursor) async {
                final page = await api.listFavoriteItems(
                  folderId: folder.id,
                  cursor: cursor,
                );
                return (items: page.items, next: page.nextCursor);
              },
              (item, refresh) => Tile(
                item.titleSnapshot.isEmpty ||
                    (!item.available && item.targetKind == FavoriteItemTargetKind.wiki)
                    ? c.tr('favorites.unavailable')
                    : item.titleSnapshot,
                onTap: !item.available ||
                    (item.targetKind == FavoriteItemTargetKind.wiki &&
                        (item.targetCode.isEmpty || item.schoolSlug.isEmpty))
                    ? null
                    : () => openTarget(
                        c,
                        item.targetKind.value,
                        item.targetCode,
                        item.schoolSlug,
                      ),
                caption: [
                  if (item.targetKind == FavoriteItemTargetKind.wiki)
                    c.tr('search.kinds.wiki'),
                  if (!item.available)
                    c.tr('favorites.unavailable')
                  else
                    item.targetCode,
                ].join(' · '),
                menu: Checkbox(
                  value: selected.contains(item.id),
                  onChanged: (v) => set(() {
                    if (v!) {
                      selected.add(item.id);
                    } else {
                      selected.remove(item.id);
                    }
                  }),
                ),
                actions: [
                  Run(c.tr('common.refresh'), () async {
                    await api.refreshFavoriteItem(
                      id: item.id,
                      idempotencyKey: nonce(),
                    );
                    refresh();
                  }),
                ],
              ),
              key: ValueKey(folder.id),
            ),
        ]);
      },
    );
  });
}

Future<Uint8List> exportAllFavorites(ApiClient api) async {
  final items = <ExportedFavoriteItem>[];
  final folders = <String, ExportedFavoriteFolder>{};
  final cursors = <String>{};
  DateTime? exportedAt;
  String? after;
  do {
    final page = await api.exportFavorites(afterId: after);
    if (page.deliveryPurpose != DeliveryPurpose.explicitExport) {
      throw const FormatException();
    }
    exportedAt ??= page.exportedAt;
    for (final folder in page.folders) {
      folders[folder.id] = folder;
    }
    items.addAll(page.items);
    after = page.nextAfterId;
    if (after != null && !cursors.add(after)) throw const FormatException();
  } while (after != null && after.isNotEmpty);
  return utf8.encode(
    jsonEncode({
      'exported_at': exportedAt.toIso8601String(),
      'folders': folders.values.toList(),
      'items': items,
    }),
  );
}
