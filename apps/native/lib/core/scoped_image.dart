import 'dart:async';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'ui.dart';

enum DeliveryPurpose { publicCacheable, explicitExport, memoryOnly }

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

class ShScopedImage extends StatefulWidget {
  const ShScopedImage({
    super.key,
    required this.bytes,
    this.purpose = DeliveryPurpose.memoryOnly,
    this.maxLongEdge = shMainstreamInlineLongEdgePx,
    this.width,
    this.height,
    this.fit = BoxFit.contain,
    this.semanticLabel,
    this.loadingBuilder,
    this.errorBuilder,
  });

  final Uint8List bytes;
  final DeliveryPurpose purpose;
  final int maxLongEdge;
  final double? width;
  final double? height;
  final BoxFit fit;
  final String? semanticLabel;
  final WidgetBuilder? loadingBuilder;
  final Widget Function(BuildContext context, Object error)? errorBuilder;

  @override
  State<ShScopedImage> createState() => _ShScopedImageState();
}

class _ShScopedImageState extends State<ShScopedImage> {
  SessionController? _session;
  ui.Image? _directImage;
  ImageProvider<Object>? _cachedProvider;
  Object? _error;
  int _generation = 0;
  double? _lastDpr;
  bool _invalidated = false;

  bool get _isDirectTier0 => widget.purpose != DeliveryPurpose.publicCacheable;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final nextSession = context
        .getInheritedWidgetOfExactType<AppScope>()
        ?.session;
    if (!identical(_session, nextSession)) {
      _session?.sensitive.removeListener(_onSensitiveInvalidated);
      _session = nextSession;
      if (_isDirectTier0) {
        _session?.sensitive.addListener(_onSensitiveInvalidated);
      }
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
    if (oldWidget.purpose != widget.purpose) {
      _session?.sensitive.removeListener(_onSensitiveInvalidated);
      if (_isDirectTier0) {
        _session?.sensitive.addListener(_onSensitiveInvalidated);
      }
    }
    if (!identical(oldWidget.bytes, widget.bytes)) _invalidated = false;
    if (!identical(oldWidget.bytes, widget.bytes) ||
        oldWidget.purpose != widget.purpose ||
        oldWidget.maxLongEdge != widget.maxLongEdge ||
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
    if (!_isDirectTier0) return;
    _invalidated = true;
    _releaseDirect();
    if (mounted) {
      setState(() => _error = StateError('Sensitive image scope invalidated'));
    }
  }

  void _reload(double dpr) {
    _releaseDirect();
    _releaseCachedProvider();
    if (_invalidated) return;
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
    final targetWidth = dimension(widget.width);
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

  Future<void> _decodeDirect(
    int gen,
    Uint8List bytes,
    int targetWidth,
    int targetHeight,
  ) async {
    ui.Codec? codec;
    ui.FrameInfo? frame;
    try {
      final buffer = await ui.ImmutableBuffer.fromUint8List(bytes);
      if (!mounted || gen != _generation) {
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
      if (!mounted || gen != _generation) {
        codec.dispose();
        return;
      }
      frame = await codec.getNextFrame();
      // Single-frame image: release Codec immediately after extracting FrameInfo.image.
      codec.dispose();
      codec = null;
      if (!mounted || gen != _generation) {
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
      if (mounted && gen == _generation) {
        setState(() => _error = err);
      }
    }
  }

  @override
  void dispose() {
    _session?.sensitive.removeListener(_onSensitiveInvalidated);
    _releaseDirect();
    _releaseCachedProvider();
    super.dispose();
  }

  Widget _buildError(BuildContext context, Object error) =>
      widget.errorBuilder?.call(context, error) ??
      const Icon(Icons.broken_image_outlined);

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
