import 'dart:async';

import '../../api/binary.gen.dart';
import '../../core/ui.dart';

final _uuid = RegExp(r'^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$');

WikiImage? revisionImage(WikiPage page, String? assetId) {
  if (!RegExp(r'^[a-z0-9-]+$').hasMatch(page.school) ||
      !RegExp(r'^[1-9]\d{9}$').hasMatch(page.shortCode) ||
      !_uuid.hasMatch(page.revision.id) ||
      assetId == null ||
      !_uuid.hasMatch(assetId)) {
    return null;
  }
  final expected = BinaryEndpoint.getSchoolWikiRevisionImage.template
      .replaceFirst('{school}', page.school)
      .replaceFirst('{short_code}', page.shortCode)
      .replaceFirst('{revision_id}', page.revision.id)
      .replaceFirst('{asset_id}', assetId);
  final image = page.images.where((i) => i.assetId == assetId).firstOrNull;
  if (image == null ||
      image.url != expected ||
      !const {'image/jpeg', 'image/png'}.contains(image.mimeType) ||
      image.sizeBytes <= 0 ||
      image.sizeBytes > 20 * 1024 * 1024) {
    return null;
  }
  return image;
}

class RevisionImage extends StatefulWidget {
  const RevisionImage(this.image, this.alt, {super.key});
  final WikiImage image;
  final String alt;
  @override
  State<RevisionImage> createState() => _RevisionImageState();
}

class _RevisionImageState extends State<RevisionImage> {
  late final session = context.session;
  PreviewCancellation? pending;
  MemoryImage? provider;
  bool failed = false;

  @override
  void initState() {
    super.initState();
    session.sensitive.addListener(clear);
    unawaited(load());
  }

  @override
  void didUpdateWidget(RevisionImage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.image.url != widget.image.url) unawaited(load());
  }

  void release() {
    pending?.cancel();
    pending = null;
    final old = provider;
    provider = null;
    if (old != null) PaintingBinding.instance.imageCache.evict(old);
  }

  void clear() {
    release();
    if (mounted) setState(() => failed = true);
  }

  @override
  void dispose() {
    session.sensitive.removeListener(clear);
    release();
    super.dispose();
  }

  Future<void> load() async {
    release();
    final request = pending = PreviewCancellation();
    final image = widget.image;
    setState(() => failed = false);
    try {
      final data = await session.http.preview(
        image.url,
        image.mimeType,
        cancellation: request,
      );
      if (!mounted || pending != request) return;
      if (data.length != image.sizeBytes) throw const FormatException();
      setState(() => provider = MemoryImage(data));
    } catch (_) {
      if (mounted && pending == request) clear();
    } finally {
      if (pending == request) pending = null;
    }
  }

  Widget retry() => Wrap(
    children: [
      Text(
        [
          if (widget.alt.isNotEmpty) widget.alt,
          context.tr('wiki.imageFailed'),
        ].join(' · '),
      ),
      TextButton(onPressed: load, child: Text(context.tr('common.retry'))),
    ],
  );

  @override
  Widget build(BuildContext context) {
    if (failed) return retry();
    final value = provider;
    if (value == null) return const Center(child: CircularProgressIndicator());
    return Image(
      image: value,
      semanticLabel: widget.alt,
      fit: BoxFit.contain,
      errorBuilder: (_, _, _) {
        PaintingBinding.instance.imageCache.evict(value);
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted && provider == value) clear();
        });
        return retry();
      },
    );
  }
}
