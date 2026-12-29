import 'dart:convert';
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:pdfrx/pdfrx.dart';

import '../core/scoped_image.dart';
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

  @override
  Widget build(BuildContext context) {
    if (widget.mime == 'application/pdf') {
      return SizedBox(
        height: 420,
        child: PdfViewer.data(widget.bytes, sourceName: name),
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
    return Text(
      utf8.decode(widget.bytes.take(256 * 1024).toList(), allowMalformed: true),
    );
  }
}
