import 'dart:async';
import 'dart:math' as math;
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'ui.dart';

export '../api/generated/api.dart' show DeliveryPurpose;

const int shDefaultImageCacheMaxCount = 128;
const int shDefaultImageCacheMaxBytes = 32 << 20;
const int shLowMemoryImageCacheMaxCount = 64;
const int shLowMemoryImageCacheMaxBytes = 16 << 20;

const int shMainstreamThumbnailLongEdgePx = 1024;
const int shMainstreamInlineLongEdgePx = 1600;

void configureStuHelperImageCache({bool lowMemory = false}) {
  final cache = PaintingBinding.instance.imageCache;
  cache.maximumSize = lowMemory
      ? shLowMemoryImageCacheMaxCount
      : shDefaultImageCacheMaxCount;
  cache.maximumSizeBytes = lowMemory
      ? shLowMemoryImageCacheMaxBytes
      : shDefaultImageCacheMaxBytes;
}

int resolveBoundedDecodeDimension({
  double? logicalExtent,
  required double devicePixelRatio,
  required int maxLongEdgePx,
}) {
  final cap = maxLongEdgePx.clamp(1, 4096);
  if (logicalExtent == null || !logicalExtent.isFinite || logicalExtent <= 0) {
    return cap;
  }
  final scaled = (logicalExtent * devicePixelRatio).ceil();
  return scaled.clamp(1, cap);
}

// Replacing a resource or dropping its view also drops the completed Future
// that owns its bytes. A retry always starts with a new scope and token.
class ScopedPreview extends StatefulWidget {
  const ScopedPreview({
    required this.path,
    required this.mime,
    required this.school,
    required this.revision,
    required this.display,
    this.protectedContent,
    this.fallback,
    this.externalAvatar = false,
    super.key,
  });
  final String path, mime, school;
  final Object revision;
  final bool? protectedContent;
  final Widget? fallback;
  final bool externalAvatar;
  final Widget Function(Uint8List bytes, ReadScope scope) display;
  @override
  State<ScopedPreview> createState() => _ScopedPreviewState();
}

class _ScopedPreviewState extends State<ScopedPreview> {
  late final session = context.session;
  PreviewCancellation? request;
  void release() {
    request?.cancel();
    request = null;
  }

  ReadScope? scope;

  @override
  void initState() {
    super.initState();
    session.mediaChanges.addListener(clear);
    reset();
  }

  void clear() {
    release();
    if (mounted) setState(() => scope = null);
  }

  void reset() {
    release();
    scope = session.captureRead(widget.school, widget.path, widget.revision);
  }

  @override
  void didUpdateWidget(ScopedPreview oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.path != widget.path ||
        oldWidget.revision != widget.revision ||
        oldWidget.mime != widget.mime ||
        oldWidget.externalAvatar != widget.externalAvatar ||
        oldWidget.school != widget.school) {
      reset();
    }
  }

  @override
  void dispose() {
    session.mediaChanges.removeListener(clear);
    release();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (!TickerMode.valuesOf(context).enabled) {
      // Unmount Load and its bytes. Only an unchanged scope may reload on return.
      release();
      return const SizedBox.shrink();
    }
    final captured = scope;
    if (captured == null || !session.accepts(captured)) {
      return widget.fallback ??
          TextButton(
            onPressed: () => setState(reset),
            child: Text(context.tr('common.retry')),
          );
    }
    return Load(
      key: ValueKey((captured, widget.mime)),
      protectedContent: widget.protectedContent,
      fallback: widget.fallback,
      () {
        final token = request = PreviewCancellation();
        return session.scopedRead(
          captured,
          () => widget.externalAvatar
              ? session.http.externalAvatar(widget.path, cancellation: token)
              : session.http.preview(
                  widget.path,
                  widget.mime,
                  cancellation: token,
                ),
          () => mounted && request == token && scope == captured,
        );
      },
      (bytes, _) => session.accepts(captured) && scope == captured
          ? widget.display(bytes, captured)
          : const SizedBox.shrink(),
    );
  }
}

class ShScopedImage extends StatefulWidget {
  const ShScopedImage({
    super.key,
    required this.bytes,
    this.scope,
    this.purpose = DeliveryPurpose.memoryOnly,
    this.maxLongEdge = shMainstreamInlineLongEdgePx,
    this.maxDecodeWidth,
    this.width,
    this.height,
    this.fit = BoxFit.contain,
    this.semanticLabel,
    this.loadingBuilder,
    this.errorBuilder,
  });

  final Uint8List bytes;
  final ReadScope? scope;
  final DeliveryPurpose purpose;
  final int maxLongEdge;

  /// A logical-pixel decode limit that does not set the image's layout width.
  final double? maxDecodeWidth;
  final double? width;
  final double? height;
  final BoxFit fit;
  final String? semanticLabel;
  final WidgetBuilder? loadingBuilder;
  final Widget Function(BuildContext context, Object error)? errorBuilder;

  @override
  State<ShScopedImage> createState() => _ShScopedImageState();
}

// Limit simultaneous engine buffers and codec allocations. Recheck the
// generation after admission so obsolete work never starts decoding.
class _DecodeBudget {
  final slots = List<Future<void>?>.filled(2, null);
  int next = 0;
}

final _decodeBudgets = Expando<_DecodeBudget>();

class _ShScopedImageState extends State<ShScopedImage> {
  SessionController? _session;
  ReadScope? _scope;
  ui.Image? _directImage;
  ImageProvider<Object>? _cachedProvider;
  Object? _error;
  int _generation = 0;
  double? _lastDpr;
  bool _invalidated = false;

  bool get _isDirectTier0 =>
      widget.purpose != DeliveryPurpose.publicCacheable ||
      requiresDirectDecode(widget.bytes);

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final nextSession = context
        .dependOnInheritedWidgetOfExactType<AppScope>()
        ?.session;
    if (!identical(_session, nextSession)) {
      if (_session != null) _onSensitiveInvalidated();
      _session?.mediaChanges.removeListener(_onSensitiveInvalidated);
      _session = nextSession;
      _session?.mediaChanges.addListener(_onSensitiveInvalidated);
    }
    if (!TickerMode.valuesOf(context).enabled) {
      _onSensitiveInvalidated();
      return;
    }
    final dpr = MediaQuery.maybeDevicePixelRatioOf(context) ?? 1.0;
    if (_lastDpr == null || (_lastDpr! - dpr).abs() > 0.01) {
      _lastDpr = dpr;
      _reload(dpr);
    }
  }

  @override
  void didUpdateWidget(covariant ShScopedImage oldWidget) {
    super.didUpdateWidget(oldWidget);
    final replaced =
        !identical(oldWidget.bytes, widget.bytes) ||
        oldWidget.scope != widget.scope;
    if (replaced) _invalidated = false;
    if (replaced ||
        oldWidget.purpose != widget.purpose ||
        oldWidget.maxLongEdge != widget.maxLongEdge ||
        oldWidget.maxDecodeWidth != widget.maxDecodeWidth ||
        oldWidget.width != widget.width ||
        oldWidget.height != widget.height) {
      _reload(_lastDpr ?? 1.0);
    }
  }

  void _releaseDirect() {
    _generation++;
    final img = _directImage;
    _directImage = null;
    img?.dispose();
  }

  void _releaseCachedProvider() {
    final provider = _cachedProvider;
    _cachedProvider = null;
    if (provider != null) {
      unawaited(provider.evict());
    }
  }

  void _onSensitiveInvalidated() {
    _invalidated = true;
    _releaseCachedProvider();
    _releaseDirect();
    if (mounted) {
      setState(() => _error = StateError('Sensitive image scope invalidated'));
    }
  }

  void _reload(double dpr) {
    _releaseDirect();
    _releaseCachedProvider();
    _scope =
        widget.scope ??
        _session?.captureRead(_session!.http.school, widget.bytes, _generation);
    if (_invalidated || !_current(_generation)) return;
    _error = null;
    final lowMemory =
        PaintingBinding.instance.imageCache.maximumSizeBytes <=
        shLowMemoryImageCacheMaxBytes;
    final cap = widget.maxLongEdge.clamp(
      1,
      lowMemory
          ? (widget.maxLongEdge <= shMainstreamThumbnailLongEdgePx ? 720 : 1200)
          : shMainstreamInlineLongEdgePx,
    );
    int dimension(double? extent) => resolveBoundedDecodeDimension(
      logicalExtent: extent,
      devicePixelRatio: dpr,
      maxLongEdgePx: cap,
    );
    final targetWidth = math.min(
      dimension(widget.width),
      dimension(widget.maxDecodeWidth),
    );
    final targetHeight = dimension(widget.height);

    if (!_isDirectTier0) {
      _cachedProvider = ResizeImage(
        MemoryImage(widget.bytes),
        width: targetWidth,
        height: targetHeight,
        policy: ResizeImagePolicy.fit,
      );
      return;
    }

    final gen = ++_generation;
    unawaited(_decodeDirect(gen, widget.bytes, targetWidth, targetHeight));
  }

  bool _current(int gen) =>
      mounted &&
      gen == _generation &&
      (_scope == null || _session?.accepts(_scope!) == true);

  Future<void> _decodeDirect(
    int gen,
    Uint8List bytes,
    int targetWidth,
    int targetHeight,
  ) async {
    final owner = _session ?? Zone.current;
    final budget = _decodeBudgets[owner] ??= _DecodeBudget();
    final slot = budget.next++ % budget.slots.length;
    final prior = budget.slots[slot];
    final done = Completer<void>();
    budget.slots[slot] = done.future;
    ui.Codec? codec;
    ui.FrameInfo? frame;
    try {
      if (prior != null) await prior;
      if (!_current(gen)) return;
      final buffer = await ui.ImmutableBuffer.fromUint8List(bytes);
      if (!_current(gen)) {
        buffer.dispose();
        return;
      }
      // Bound both axes without stretching a portrait or a panoramic image.
      codec = await ui.instantiateImageCodecWithSize(
        buffer,
        getTargetSize: (width, height) {
          if (width <= targetWidth && height <= targetHeight) {
            return const ui.TargetImageSize();
          }
          return width * targetHeight >= height * targetWidth
              ? ui.TargetImageSize(width: targetWidth)
              : ui.TargetImageSize(height: targetHeight);
        },
      );
      if (!_current(gen)) {
        codec.dispose();
        return;
      }
      frame = await codec.getNextFrame();
      // Single-frame image: release Codec immediately after extracting FrameInfo.image.
      codec.dispose();
      codec = null;
      if (!_current(gen)) {
        frame.image.dispose();
        return;
      }
      final prev = _directImage;
      setState(() {
        _directImage = frame!.image;
        _error = null;
      });
      prev?.dispose();
    } catch (err) {
      codec?.dispose();
      frame?.image.dispose();
      if (_current(gen)) {
        setState(() => _error = err);
      }
    } finally {
      if (budget.slots[slot] == done.future) budget.slots[slot] = null;
      done.complete();
    }
  }

  @override
  void dispose() {
    _session?.mediaChanges.removeListener(_onSensitiveInvalidated);
    _releaseDirect();
    _releaseCachedProvider();
    super.dispose();
  }

  Widget _buildError(BuildContext context, Object error) =>
      widget.errorBuilder?.call(context, error) ??
      const ShIcon(ShIconName.image);

  @override
  Widget build(BuildContext context) {
    if (_error != null) return _buildError(context, _error!);

    if (!_isDirectTier0) {
      final provider = _cachedProvider;
      if (provider == null) {
        return widget.loadingBuilder?.call(context) ?? const SizedBox.shrink();
      }
      return Image(
        image: provider,
        width: widget.width,
        height: widget.height,
        fit: widget.fit,
        semanticLabel: widget.semanticLabel,
        errorBuilder: (ctx, err, _) {
          unawaited(provider.evict());
          return _buildError(ctx, err);
        },
      );
    }

    final image = _directImage;
    if (image == null) {
      return widget.loadingBuilder?.call(context) ??
          SizedBox(width: widget.width, height: widget.height);
    }
    final rendered = RawImage(
      image: image,
      width: widget.width,
      height: widget.height,
      fit: widget.fit,
      filterQuality: FilterQuality.medium,
    );
    if (widget.semanticLabel != null && widget.semanticLabel!.isNotEmpty) {
      return Semantics(
        label: widget.semanticLabel,
        image: true,
        child: ExcludeSemantics(child: rendered),
      );
    }
    return rendered;
  }
}
