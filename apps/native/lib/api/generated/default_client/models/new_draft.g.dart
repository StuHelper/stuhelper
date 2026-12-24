// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'new_draft.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NewDraft _$NewDraftFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'kind',
      'parent_id',
      'payload',
      'root_id',
      'school',
      'target_id',
      'target_kind',
    ],
    requiredKeys: const [
      'kind',
      'payload',
      'school',
      'target_id',
      'target_kind',
    ],
    disallowNullValues: const [
      'kind',
      'parent_id',
      'payload',
      'root_id',
      'school',
      'target_id',
      'target_kind',
    ],
  );
  return NewDraft(
    kind: NewDraft._read_kind(json['kind']),
    parentId: json['parent_id'] as String?,
    payload: DraftPayload.fromJson(json['payload'] as Map<String, dynamic>),
    rootId: json['root_id'] as String?,
    school: json['school'] as String,
    targetId: json['target_id'] as String,
    targetKind: NewDraft._read_targetKind(json['target_kind']),
  );
}

Map<String, dynamic> _$NewDraftToJson(NewDraft instance) => <String, dynamic>{
  'kind': ?NewDraft._write_kind(instance.kind),
  'parent_id': ?instance.parentId,
  'payload': instance.payload.toJson(),
  'root_id': ?instance.rootId,
  'school': instance.school,
  'target_id': instance.targetId,
  'target_kind': ?NewDraft._write_targetKind(instance.targetKind),
};
