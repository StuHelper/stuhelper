// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_restricted_history.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiRestrictedHistory _$WikiRestrictedHistoryFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['markdown', 'revision', 'suppressed'],
    requiredKeys: const ['markdown', 'revision', 'suppressed'],
    disallowNullValues: const ['markdown', 'revision', 'suppressed'],
  );
  return WikiRestrictedHistory(
    markdown: json['markdown'] as String,
    revision: WikiRevision.fromJson(json['revision'] as Map<String, dynamic>),
    suppressed: json['suppressed'] as bool,
  );
}

Map<String, dynamic> _$WikiRestrictedHistoryToJson(
  WikiRestrictedHistory instance,
) => <String, dynamic>{
  'markdown': instance.markdown,
  'revision': instance.revision.toJson(),
  'suppressed': instance.suppressed,
};
