// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_diff.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDiff _$WikiDiffFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['added_lines', 'from', 'removed_lines', 'to'],
    requiredKeys: const ['added_lines', 'from', 'removed_lines', 'to'],
    disallowNullValues: const ['from', 'to'],
  );
  return WikiDiff(
    addedLines: WikiDiff._read_addedLines(json['added_lines']),
    from: WikiVersionText.fromJson(json['from'] as Map<String, dynamic>),
    removedLines: WikiDiff._read_removedLines(json['removed_lines']),
    to: WikiVersionText.fromJson(json['to'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$WikiDiffToJson(WikiDiff instance) => <String, dynamic>{
  'added_lines': WikiDiff._write_addedLines(instance.addedLines),
  'from': instance.from.toJson(),
  'removed_lines': WikiDiff._write_removedLines(instance.removedLines),
  'to': instance.to.toJson(),
};
