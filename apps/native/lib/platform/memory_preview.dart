import 'dart:convert';
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:pdfrx/pdfrx.dart';

class MemoryPreview extends StatefulWidget {
  const MemoryPreview(this.bytes, this.mime, {super.key});
  final Uint8List bytes;
  final String mime;
  @override
  State<MemoryPreview> createState() => _MemoryPreviewState();
}

class _MemoryPreviewState extends State<MemoryPreview> {
  final name = UniqueKey().toString();
  @override
  void dispose() {
    if (widget.mime.startsWith('image/')) {
      PaintingBinding.instance.imageCache.evict(MemoryImage(widget.bytes));
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (widget.mime == 'application/pdf') {
      return SizedBox(
        height: 420,
        child: PdfViewer.data(widget.bytes, sourceName: name),
      );
    }
    if (widget.mime.startsWith('image/')) {
      return Image.memory(
        widget.bytes,
        errorBuilder: (c, e, s) => const Icon(Icons.broken_image),
      );
    }
    return Text(
      utf8.decode(widget.bytes.take(256 * 1024).toList(), allowMalformed: true),
    );
  }
}
