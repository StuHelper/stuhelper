import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/features/wiki/comparison.dart';

void main() {
  test('insertions do not shift unrelated lines in a later edit', () {
    final aligned = alignWikiText(
      ['one', 'two', 'three', 'four'],
      ['new', 'one', 'two', '3', 'four'],
    ).toList();
    expect(aligned, [
      (left: null, right: 'new'),
      (left: 'one', right: 'one'),
      (left: 'two', right: 'two'),
      (left: 'three', right: '3'),
      (left: 'four', right: 'four'),
    ]);
  });
  test('both sides round trip including blank lines and repeated tokens', () {
    final random = Random(17);
    List<String> sample() => List.generate(
      random.nextInt(40),
      (_) => ['a', 'a', '', 'b', 'c', 'x'][random.nextInt(6)],
    );
    for (var i = 0; i < 250; i++) {
      final old = sample(), next = sample();
      final pairs = alignWikiText(old, next).toList();
      expect(pairs.map((p) => p.left).nonNulls, old);
      expect(pairs.map((p) => p.right).nonNulls, next);
    }
  });
  test('inline highlights whole graphemes and preserves common words', () {
    final runs = wikiInlineChanges('A 👩‍🏫 e\u0301', 'A 👨‍🏫 e\u0301');
    expect(runs.left, [
      (text: 'A ', changed: false),
      (text: '👩‍🏫', changed: true),
      (text: ' e\u0301', changed: false),
    ]);
    expect(runs.right[1], (text: '👨‍🏫', changed: true));
  });
  test(
    'large inputs keep the entire source outside the detailed diff budget',
    () {
      final rows = alignWikiText(
        List.filled(1800, 'old'),
        List.filled(1900, 'new'),
      ).toList();
      expect(rows.length, 1900);
      expect(rows.last, (left: null, right: 'new'));
      expect(wikiInlineChanges('x' * 1800, 'y').left.single.text.length, 1800);
    },
  );
}
