import 'package:diffutil_dart/diffutil.dart' as diff;
import 'package:flutter/widgets.dart' show StringCharacters;

typedef WikiPair = ({String? left, String? right});
typedef WikiPart = ({String text, bool changed});

// Keep a link from each surviving item to its old position. Moves are edits
// in a revision, so the surviving positions are strictly increasing.
Iterable<WikiPair> alignWikiText(
  List<String> before,
  List<String> after,
) sync* {
  var start = 0;
  while (start < before.length &&
      start < after.length &&
      before[start] == after[start]) {
    yield (left: before[start], right: after[start]);
    start++;
  }
  var end = before.length, nextEnd = after.length;
  while (end > start &&
      nextEnd > start &&
      before[end - 1] == after[nextEnd - 1]) {
    end--;
    nextEnd--;
  }
  final old = before.sublist(start, end), next = after.sublist(start, nextEnd);
  // Bound the quadratic worst case of entirely unrelated documents. All
  // source text is still shown if the middle is too large for fine alignment.
  final matches = <int?>[];
  if (old.isNotEmpty && next.isNotEmpty && old.length + next.length <= 3200) {
    matches.addAll(Iterable.generate(old.length));
    for (final edit
        in diff.calculateListDiff(old, next, detectMoves: false).getUpdates()) {
      switch (edit) {
        case diff.Remove(:final position, :final count):
          matches.removeRange(position, position + count);
        case diff.Insert(:final position, :final count):
          matches.insertAll(position, List.filled(count, null));
        default:
          throw StateError(
            'Unexpected move or mutation of an immutable string',
          );
      }
    }
  }

  var i = 0, j = 0;
  for (var k = 0; k <= matches.length; k++) {
    final last = k == matches.length;
    final oldIndex = last ? old.length : matches[k];
    if (oldIndex == null) continue;
    final newIndex = last ? next.length : k;
    while (i < oldIndex || j < newIndex) {
      yield (
        left: i < oldIndex ? old[i++] : null,
        right: j < newIndex ? next[j++] : null,
      );
    }
    if (!last) yield (left: old[i++], right: next[j++]);
  }
  while (end < before.length) {
    yield (left: before[end++], right: after[nextEnd++]);
  }
}

// Runs are built for visible rows only. Never split an emoji or an accented
// grapheme into multiple styled spans.
({List<WikiPart> left, List<WikiPart> right}) wikiInlineChanges(
  String? a,
  String? b,
) {
  final left = <WikiPart>[], right = <WikiPart>[];
  void append(List<WikiPart> parts, String? text, bool changed) {
    if (text == null) return;
    if (parts.isNotEmpty && parts.last.changed == changed) {
      text = parts.removeLast().text + text;
    }
    parts.add((text: text, changed: changed));
  }

  if (a == null || b == null || a == b || a.length + b.length > 1500) {
    append(left, a, a != b);
    append(right, b, a != b);
  } else {
    for (final pair in alignWikiText(
      a.characters.toList(),
      b.characters.toList(),
    )) {
      append(left, pair.left, pair.left != pair.right);
      append(right, pair.right, pair.left != pair.right);
    }
  }
  return (left: left, right: right);
}
