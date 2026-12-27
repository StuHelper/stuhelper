import 'dart:convert';

import '../../core/ui.dart';

List<Campus> schoolCampuses(BuildContext c) =>
    c.session.schools.where((s) => s.slug == c.school).firstOrNull?.campuses ??
    const [];

List<String> parseTags(String input, {required int max, required int length}) {
  final result = <String>[], seen = <String>{};
  for (final piece in input.split(RegExp(r'[,，\n]'))) {
    final tag = piece.trim();
    if (tag.isEmpty || !seen.add(tag.toLowerCase())) continue;
    if (tag.runes.length > length || result.length >= max) {
      throw const FormatException();
    }
    result.add(tag);
  }
  return result;
}

int numberIn(String input, int min, int max) {
  final n = int.tryParse(input);
  if (n == null || !RegExp(r'^\d+$').hasMatch(input) || n < min || n > max) {
    throw const FormatException();
  }
  return n;
}

// Keep the key only for an identical retry after an uncertain response.
class CommunityWrite {
  bool busy = false;
  String? _input;
  String _key = '';
  Future<void> run(Object input, Future<void> Function(String key) send) async {
    if (busy) return;
    busy = true;
    try {
      final next = jsonEncode(input);
      if (_input != next) {
        _key = nonce();
        _input = next;
      }
      await send(_key);
      _input = null;
    } catch (e) {
      final status = statusOf(e);
      if (status != null && status >= 400 && status < 500) _input = null;
      rethrow;
    } finally {
      busy = false;
    }
  }
}

Widget publicName(BuildContext c, String username) => TextButton(
  onPressed: () => c.visit('publicProfile', {'username': username}),
  child: Text('@$username'),
);
