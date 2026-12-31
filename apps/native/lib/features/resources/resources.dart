import 'dart:async';
import 'dart:convert';

import '../../core/ui.dart';
import '../../api/binary.gen.dart';
import '../../platform/file_bridge.dart';
import '../favorites/favorites.dart';
import '../moderation/report.dart';
import '../moderation/triage.dart';

part 'browse.dart';
part 'detail.dart';
part 'editor.dart';

class AssetPicker extends StatefulWidget {
  const AssetPicker(
    this.files, {
    super.key,
    this.image = false,
    this.purpose,
    this.maxFiles,
    this.onBusyChanged,
    this.label,
    this.school,
  });
  final Map<String, String> files;
  final bool image;
  final CreateUploadBodyPurpose? purpose;
  final int? maxFiles;
  final ValueChanged<bool>? onBusyChanged;
  final String? label, school;

  @override
  State<AssetPicker> createState() => _AssetPickerState();
}

class _AssetPickerState extends State<AssetPicker> {
  double? _progress;
  PreviewCancellation? _upload;
  late final session = context.session;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!TickerMode.valuesOf(context).enabled) _upload?.cancel();
  }

  @override
  void didUpdateWidget(AssetPicker oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.school != widget.school || oldWidget.files != widget.files) {
      _upload?.cancel();
    }
  }

  @override
  void dispose() {
    _upload?.cancel();
    super.dispose();
  }

  Future<void> pick() async {
    final purpose =
        widget.purpose ??
        (widget.image
            ? CreateUploadBodyPurpose.communityImage
            : CreateUploadBodyPurpose.resourceFile);
    final scoped = !isAccountUpload(purpose);
    if (!session.member || session.closing || !session.foreground.value) return;
    final owner = (
      session.sessionEpoch,
      session.http.principal,
      scoped ? session.schoolEpoch : null,
      session.denialEpoch,
    );
    final school = scoped ? widget.school ?? context.school : '';
    final token = _upload = PreviewCancellation();
    widget.onBusyChanged?.call(true);
    bool active() =>
        mounted &&
        token.active &&
        _upload == token &&
        session.member &&
        !session.closing &&
        owner ==
            (
              session.sessionEpoch,
              session.http.principal,
              scoped ? session.schoolEpoch : null,
              session.denialEpoch,
            );
    void invalidate() {
      if (!active()) token.cancel();
    }

    final changes = Listenable.merge([session.sensitive, session.navigation]);
    changes.addListener(invalidate);
    try {
      final file = await session.runSystemPicker(
        () => session.picker.pick(image: widget.image),
        cancel: token.cancelToken,
      );
      if (file == null || !active() || !session.foreground.value) return;
      if (file.size <= 0) throw const FormatException();
      setState(() => _progress = 0);
      final id = await session.http.upload(
        file,
        purpose,
        cancellation: token,
        schoolSlug: school.isEmpty ? null : school,
        progress: (n) {
          if (active()) setState(() => _progress = n / file.size);
        },
      );
      if (active()) setState(() => widget.files[id] = file.name);
    } catch (_) {
      if (active()) rethrow;
    } finally {
      changes.removeListener(invalidate);
      if (_upload == token) {
        _upload = null;
        if (mounted) widget.onBusyChanged?.call(false);
        if (mounted) setState(() => _progress = null);
      }
    }
  }

  @override
  Widget build(BuildContext c) => StackList([
    for (final entry in widget.files.entries)
      ListTile(
        title: Text(entry.value),
        trailing: IconButton(
          onPressed: () => setState(() => widget.files.remove(entry.key)),
          icon: const ShIcon(ShIconName.x),
        ),
      ),
    if (_progress != null) ...[
      LinearProgressIndicator(value: _progress),
      TextButton(
        onPressed: () => _upload?.cancel(),
        child: Text(c.tr('common.cancel')),
      ),
    ],
    Run(
      c.tr(
        widget.label ?? (widget.image ? 'community.image' : 'resources.files'),
      ),
      widget.maxFiles != null && widget.files.length >= widget.maxFiles!
          ? null
          : pick,
    ),
  ]);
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
                      subtitle: Text(
                        formatBytes(f.sizeBytes),
                        textDirection: TextDirection.ltr,
                        style: const TextStyle(fontFeatures: tabular),
                      ),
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
