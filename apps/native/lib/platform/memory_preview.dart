import 'dart:convert';
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:pdfrx/pdfrx.dart';

import '../core/scoped_image.dart';
import '../l10n/localizations.dart';
import '../theme/icons.gen.dart';
import '../core/session_controller.dart' show ReadScope;

class MemoryPreview extends StatefulWidget {
  const MemoryPreview(this.bytes, this.mime, {super.key, this.scope});
  final Uint8List bytes;
  final ReadScope? scope;
  final String mime;
  @override
  State<MemoryPreview> createState() => _MemoryPreviewState();
}

class _MemoryPreviewState extends State<MemoryPreview> {
  final name = UniqueKey().toString();
  final controller = PdfViewerController();
  int page = 1, count = 0;
  late final params = PdfViewerParams(
    maxImageBytesCachedOnMemory: 16 << 20,
    onViewerReady: (document, _) {
      if (mounted) setState(() => count = document.pages.length);
    },
    onPageChanged: (value) {
      if (mounted && value != null && page != value) {
        setState(() => page = value);
      }
    },
  );

  @override
  Widget build(BuildContext context) {
    if (widget.mime == 'application/pdf') {
      return PdfViewport(
        page: page,
        count: count,
        onPage: (value) => controller.goToPage(pageNumber: value),
        child: PdfViewer.data(
          widget.bytes,
          sourceName: name,
          controller: controller,
          params: params,
        ),
      );
    }
    if (widget.mime.startsWith('image/')) {
      return ShScopedImage(
        bytes: widget.bytes,
        scope: widget.scope,
        purpose: DeliveryPurpose.memoryOnly,
        maxLongEdge: shMainstreamInlineLongEdgePx,
        errorBuilder: (_, _) => const ShIcon(ShIconName.image),
      );
    }
    return _TextPreview(widget.bytes, key: ObjectKey(widget.bytes));
  }
}

// Keep only the visible UTF-8 page decoded, including for large evidence files.
class _TextPreview extends StatefulWidget {
  const _TextPreview(this.bytes, {super.key});
  final Uint8List bytes;
  @override
  State<_TextPreview> createState() => _TextPreviewState();
}

class _TextPreviewState extends State<_TextPreview> {
  static const chunk = 16 * 1024;
  int page = 0;
  int boundary(int i) {
    final bytes = widget.bytes;
    final offset = i * chunk;
    if (offset >= bytes.length) return bytes.length;
    var index = offset;
    while (index > 0 && index > offset - 3 && (bytes[index] & 0xc0) == 0x80) {
      index--;
    }
    return index;
  }

  @override
  Widget build(BuildContext c) {
    final count = (widget.bytes.length + chunk - 1) ~/ chunk;
    final text = Text(
      utf8.decode(
        Uint8List.sublistView(widget.bytes, boundary(page), boundary(page + 1)),
        allowMalformed: true,
      ),
    );
    if (count <= 1) return text;
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Wrap(
          alignment: WrapAlignment.center,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            TextButton(
              onPressed: page == 0 ? null : () => setState(() => page--),
              child: Text(c.tr('common.back')),
            ),
            Text('${page + 1} / $count', textDirection: TextDirection.ltr),
            TextButton(
              onPressed: page + 1 == count
                  ? null
                  : () => setState(() => page++),
              child: Text(c.tr('common.next')),
            ),
          ],
        ),
        SizedBox(
          height: 320,
          child: SingleChildScrollView(
            key: ValueKey(page),
            primary: false,
            child: text,
          ),
        ),
      ],
    );
  }
}

class PdfViewport extends StatelessWidget {
  const PdfViewport({
    super.key,
    required this.page,
    required this.count,
    required this.onPage,
    required this.child,
  });
  final int page, count;
  final ValueChanged<int> onPage;
  final Widget child;

  void _move(int step) {
    final next = page + step;
    if (next >= 1 && next <= count) onPage(next);
  }

  @override
  Widget build(BuildContext context) {
    final labels = MaterialLocalizations.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SizedBox(
          height: (MediaQuery.sizeOf(context).height * .57).clamp(220, 460),
          width: double.infinity,
          child: child,
        ),
        if (count > 1)
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              IconButton(
                tooltip: labels.previousPageTooltip,
                onPressed: page <= 1 ? null : () => _move(-1),
                icon: const ShIcon(ShIconName.chevronLeft),
              ),
              Flexible(
                child: Text(
                  '$page / $count',
                  textDirection: TextDirection.ltr,
                  semanticsLabel: labels.pageRowsInfoTitle(
                    page,
                    page,
                    count,
                    false,
                  ),
                ),
              ),
              IconButton(
                tooltip: labels.nextPageTooltip,
                onPressed: page >= count ? null : () => _move(1),
                icon: const ShIcon(ShIconName.chevronRight),
              ),
            ],
          ),
      ],
    );
  }
}
