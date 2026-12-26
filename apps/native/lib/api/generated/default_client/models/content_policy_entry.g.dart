// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'content_policy_entry.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ContentPolicyEntry _$ContentPolicyEntryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'content_kind',
      'id',
      'match_mode',
      'revision',
      'school',
      'term',
    ],
    requiredKeys: const ['action', 'content_kind', 'id', 'revision', 'school'],
    disallowNullValues: const [
      'action',
      'content_kind',
      'id',
      'match_mode',
      'revision',
      'school',
      'term',
    ],
  );
  return ContentPolicyEntry(
    action: ContentPolicyEntry._read_action(json['action']),
    contentKind: json['content_kind'] as String,
    id: json['id'] as String,
    matchMode: ContentPolicyEntry._read_matchMode(json['match_mode']),
    revision: ContentPolicyEntry._read_revision(json['revision']),
    school: json['school'] as String,
    term: json['term'] as String?,
  );
}

Map<String, dynamic> _$ContentPolicyEntryToJson(ContentPolicyEntry instance) =>
    <String, dynamic>{
      'action': ?ContentPolicyEntry._write_action(instance.action),
      'content_kind': instance.contentKind,
      'id': instance.id,
      'match_mode': ?ContentPolicyEntry._write_matchMode(instance.matchMode),
      'revision': ?ContentPolicyEntry._write_revision(instance.revision),
      'school': instance.school,
      'term': ?instance.term,
    };
