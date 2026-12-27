import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import '../../core/ui.dart';
import '../../platform/file_bridge.dart';
import '../../platform/memory_preview.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

part 'browse.dart';
part 'detail.dart';
part 'editor.dart';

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
  PreviewCancellation? upload;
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
      if (progress != null) ...[
        LinearProgressIndicator(value: progress),
        TextButton(
          onPressed: () => upload?.cancel(),
          child: Text(c.tr('common.cancel')),
        ),
      ],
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
                final token = upload = PreviewCancellation();
                set(() => progress = 0);
                try {
                  final id = await s.http.upload(
                    file,
                    purpose ??
                        (image
                            ? CreateUploadBodyPurpose.communityImage
                            : CreateUploadBodyPurpose.resourceFile),
                    cancellation: token,
                    schoolSlug: c.school.isEmpty ? null : c.school,
                    progress: (n) {
                      if (context.mounted) set(() => progress = n / file.size);
                    },
                  );
                  if (context.mounted &&
                      token.active &&
                      epoch == s.sessionEpoch &&
                      schoolEpoch == s.schoolEpoch) {
                    set(() => files[id] = file.name);
                  }
                } catch (_) {
                  if (token.active) rethrow;
                } finally {
                  if (context.mounted) set(() => progress = null);
                }
              },
      ),
    ]),
  );
}

bool fitsPackage(Iterable<ResourceFile> files) =>
    files.length <= 50 &&
    files.every((file) => file.sizeBytes > 0) &&
    files.fold<int>(0, (n, f) => n + f.sizeBytes) <= 2 * 1024 * 1024 * 1024;

Future<List<ResourceFile>?> choosePackageFiles(
  BuildContext c,
  List<ResourceFile> files,
) {
  final selected = fitsPackage(files) ? files.toSet() : <ResourceFile>{};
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
