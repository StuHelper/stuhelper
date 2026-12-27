import 'dart:io';
import 'dart:isolate';

import '../api/generated/api.dart';
import 'rust_core_ffi.dart';

List<WikiStructureNodeMeta> wikiMetadata(List<WikiNode> nodes) => [
  for (final n in nodes)
    WikiStructureNodeMeta(
      index: n.index,
      parentIndex: n.parentIndex,
      type: n.type.value,
      level: n.level ?? 0,
      anchor: n.anchor ?? '',
    ),
];

// Unassembled mobile hosts keep the Dart validator until their own device
// acceptance. A configured native library must pass ABI validation, never fall
// back on an error. Only structural metadata crosses the isolate boundary.
Future<WikiStructureIndex> indexWiki(List<WikiStructureNodeMeta> nodes) async {
  if (const bool.fromEnvironment('STUHELPER_CORE_FFI') ||
      (Platform.environment['STUHELPER_CORE_FFI_LIB']?.isNotEmpty ?? false)) {
    return Isolate.run(() => RustCoreFfi.open().indexWiki(nodes));
  }
  if (nodes.length > 512) return Isolate.run(() => indexWikiDart(nodes));
  return indexWikiDart(nodes);
}

WikiStructureIndex indexWikiDart(List<WikiStructureNodeMeta> nodes) {
  if (nodes.isEmpty ||
      nodes.length > 20000 ||
      nodes.first.type != 'document' ||
      nodes.first.index != 0 ||
      nodes.first.parentIndex != -1) {
    throw const FormatException();
  }
  final stack = [0];
  final starts = <int>[];
  final headings = <WikiHeadingIndexEntry>[];
  final rows = <int, int>{}, columns = <int, int>{}, cells = <int, int>{};
  var maxDepth = 0;
  for (var i = 1; i < nodes.length; i++) {
    final node = nodes[i];
    while (stack.isNotEmpty && stack.last != node.parentIndex) {
      stack.removeLast();
    }
    if (node.index != i ||
        node.type == 'document' ||
        stack.isEmpty ||
        stack.length > 64) {
      throw const FormatException();
    }
    if (stack.length > maxDepth) maxDepth = stack.length;
    final parent = nodes[stack.last];
    if (parent.index == 0) starts.add(i);
    if (parent.type == 'table_row' || parent.type == 'table_header') {
      if (node.type != 'table_cell') throw const FormatException();
      final count = cells[parent.index] = (cells[parent.index] ?? 0) + 1;
      if (count > (columns[parent.parentIndex] ?? 0)) {
        columns[parent.parentIndex] = count;
      }
    }
    if (parent.type == 'table' &&
        (node.type == 'table_row' || node.type == 'table_header')) {
      rows[parent.index] = (rows[parent.index] ?? 0) + 1;
    }
    if (node.type == 'heading' && node.anchor.isNotEmpty) {
      headings.add(
        WikiHeadingIndexEntry(
          nodeIndex: i,
          blockIndex: starts.length - 1,
          level: node.level.clamp(1, 6),
          anchor: node.anchor,
        ),
      );
    }
    stack.add(i);
  }
  for (final row in rows.entries) {
    if (row.value * (columns[row.key] ?? 0) > 20000) {
      throw const FormatException();
    }
  }
  return WikiStructureIndex(
    maxDepth: maxDepth,
    headings: headings,
    blocks: [
      for (final (i, start) in starts.indexed)
        WikiBlockSlice(
          rootNodeIndex: start,
          endNodeIndex: i + 1 < starts.length ? starts[i + 1] : nodes.length,
          kind: wikiNodeKinds[nodes[start].type]!,
          level: nodes[start].type == 'heading'
              ? nodes[start].level.clamp(1, 6)
              : nodes[start].level,
          flags: 0,
        ),
    ],
  );
}
