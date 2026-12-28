import 'dart:async';
import 'dart:typed_data';

import '../../api/binary.gen.dart';
import '../../core/ui.dart';

final wikiId = RegExp(r'^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$');
final wikiSchool = RegExp(r'^[a-z0-9][a-z0-9-]{1,47}$');
final wikiCode = RegExp(r'^[1-9]\d{9}$');
const wikiImageLimit = 20 << 20;

String? _revisionPath(
  String school,
  String code,
  String revision,
  String asset,
) {
  if (!wikiSchool.hasMatch(school) ||
      !wikiCode.hasMatch(code) ||
      !wikiId.hasMatch(revision) ||
      !wikiId.hasMatch(asset)) {
    return null;
  }
  return BinaryEndpoint.getSchoolWikiRevisionImage.template
      .replaceFirst('{school}', school)
      .replaceFirst('{short_code}', code)
      .replaceFirst('{revision_id}', revision)
      .replaceFirst('{asset_id}', asset);
}

String? _privatePath(
  BinaryEndpoint endpoint,
  String school,
  String owner,
  String asset,
) {
  if (!wikiSchool.hasMatch(school) ||
      !wikiId.hasMatch(owner) ||
      !wikiId.hasMatch(asset)) {
    return null;
  }
  return endpoint.template
      .replaceFirst('{school}', school)
      .replaceFirst('{id}', owner)
      .replaceFirst('{asset_id}', asset);
}

bool _valid(String mime, int size) =>
    (mime == 'image/jpeg' || mime == 'image/png') &&
    size > 0 &&
    size <= wikiImageLimit;

WikiImage? revisionImage(WikiPage page, String? assetId) =>
    WikiImages.published(
      page.school,
      page.shortCode,
      page.revision.id,
      page.images,
    ).publishedAsset(assetId);

// Only the currently authorized manifest can confer an image binding. A
// preview has no server URLs. Staged files have no read endpoint at all.
class WikiImages {
  WikiImages.published(
    this.school,
    this.code,
    this.revision,
    List<WikiImage> images,
  ) : published = {for (final item in images) item.assetId: item},
      uploadScope = null,
      preview = const {},
      uploads = const {},
      draft = null;

  WikiImages.preview(
    this.school,
    this.code,
    this.revision,
    this.draft,
    List<WikiPreviewImage> images,
    this.uploads,
    this.uploadScope,
  ) : published = const {},
      preview = {for (final item in images) item.assetId: item};

  final String school, code, revision;
  final String? draft;
  final ReadScope? uploadScope;
  final Map<String, WikiImage> published;
  final Map<String, WikiPreviewImage> preview;
  final Map<String, Uint8List> uploads;

  WikiImage? publishedAsset(String? asset) {
    final image = published[asset];
    if (image == null ||
        !_valid(image.mimeType, image.sizeBytes) ||
        image.url != _revisionPath(school, code, revision, image.assetId)) {
      return null;
    }
    return image;
  }

  Widget? render(WikiNode node, String locale) {
    final asset = node.assetId;
    if (asset == null || !wikiId.hasMatch(asset)) return null;
    final alt = node.alt ?? '';
    final image = publishedAsset(asset);
    if (image != null) {
      return RevisionImage(
        image,
        alt,
        school: school,
        revision: revision,
        key: ValueKey((image.url, node.index, locale)),
      );
    }
    final item = preview[asset];
    if (item == null || !_valid(item.mimeType, item.sizeBytes)) return null;
    final bytes = uploads[asset];
    if (bytes != null) {
      if (bytes.length != item.sizeBytes) return null;
      return ShScopedImage(
        bytes: bytes,
        scope: uploadScope,
        semanticLabel: alt,
        purpose: DeliveryPurpose.memoryOnly,
        errorBuilder: (c, _) => Text(c.tr('wiki.imageFailed')),
      );
    }
    final path = draft == null
        ? _revisionPath(school, code, revision, asset)
        : _privatePath(
            BinaryEndpoint.getMyWikiDraftImage,
            school,
            draft!,
            asset,
          );
    if (path == null) return null;
    return RevisionImage(
      WikiImage(
        assetId: asset,
        filename: item.filename,
        mimeType: item.mimeType,
        sizeBytes: item.sizeBytes,
        url: path,
      ),
      alt,
      school: school,
      revision: draft ?? revision,
      key: ValueKey((path, node.index, locale)),
    );
  }
}

Widget submissionImage(
  BuildContext c,
  String school,
  WikiSubmission item,
  String asset,
) {
  final path = _privatePath(
    BinaryEndpoint.getMyWikiSubmissionImage,
    school,
    item.id,
    asset,
  );
  if (path == null || !(item.imageIds ?? const []).contains(asset)) {
    return Text(c.tr('wiki.imageFailed'));
  }
  return ScopedPreview(
    path: path,
    school: school,
    revision: item.id,
    // The submission contract only lists asset IDs. This selects the image
    // preview path. Flutter's bounded decoder recognizes both PNG and JPEG.
    mime: 'image/png',
    display: (bytes, scope) => bytes.isEmpty || bytes.length > wikiImageLimit
        ? Text(c.tr('wiki.imageFailed'))
        : ShScopedImage(
            bytes: bytes,
            scope: scope,
            purpose: DeliveryPurpose.memoryOnly,
            semanticLabel: item.title,
            loadingBuilder: (c) => SizedBox(
              height: 48,
              child: Center(child: Text(c.tr('common.loading'))),
            ),
            errorBuilder: (c, _) => Text(c.tr('wiki.imageFailed')),
          ),
  );
}

class RevisionImage extends StatefulWidget {
  const RevisionImage(
    this.image,
    this.alt, {
    super.key,
    this.school,
    this.revision,
  });
  final WikiImage image;
  final String alt;
  final String? school, revision;
  @override
  State<RevisionImage> createState() => _RevisionImageState();
}

class _RevisionImageState extends State<RevisionImage> {
  late final session = context.session;
  PreviewCancellation? pending;
  Uint8List? bytes;
  ReadScope? scope;
  bool failed = false;

  @override
  void initState() {
    super.initState();
    session.mediaChanges.addListener(clear);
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
    bytes = null;
  }

  void clear() {
    release();
    if (mounted) setState(() => failed = true);
  }

  @override
  void dispose() {
    session.mediaChanges.removeListener(clear);
    release();
    super.dispose();
  }

  Future<void> load() async {
    release();
    final request = pending = PreviewCancellation();
    final image = widget.image;
    final captured = scope = session.captureRead(
      widget.school ?? session.http.school,
      image.url,
      widget.revision ?? image.url,
    );
    setState(() => failed = false);
    try {
      final data = await session.http.preview(
        image.url,
        image.mimeType,
        cancellation: request,
      );
      if (!mounted || pending != request || !session.accepts(captured)) return;
      if (data.length != image.sizeBytes) throw const FormatException();
      setState(() => bytes = data);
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
    final value = bytes;
    if (value == null) return const Center(child: CircularProgressIndicator());
    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth <= 0) return const SizedBox.shrink();
        return ShScopedImage(
          maxDecodeWidth: constraints.hasBoundedWidth
              ? constraints.maxWidth
              : null,
          bytes: value,
          scope: scope,
          purpose: DeliveryPurpose.memoryOnly,
          maxLongEdge: shMainstreamInlineLongEdgePx,
          semanticLabel: widget.alt,
          fit: BoxFit.scaleDown,
          errorBuilder: (_, _) {
            WidgetsBinding.instance.addPostFrameCallback((_) {
              if (mounted && identical(bytes, value)) clear();
            });
            return retry();
          },
        );
      },
    );
  }
}
