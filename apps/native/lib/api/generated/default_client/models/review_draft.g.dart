// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_draft.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewDraft _$ReviewDraftFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'created_at',
      'expires_at',
      'id',
      'kind',
      'parent_id',
      'payload',
      'revision',
      'root_id',
      'school',
      'target_id',
      'target_kind',
      'target_name',
      'updated_at',
      'withdrawn',
    ],
    requiredKeys: const [
      'created_at',
      'expires_at',
      'id',
      'kind',
      'payload',
      'revision',
      'school',
      'target_id',
      'target_kind',
      'target_name',
      'updated_at',
      'withdrawn',
    ],
    disallowNullValues: const [
      'created_at',
      'expires_at',
      'id',
      'kind',
      'parent_id',
      'payload',
      'revision',
      'root_id',
      'school',
      'target_id',
      'target_kind',
      'target_name',
      'updated_at',
      'withdrawn',
    ],
  );
  return ReviewDraft(
    createdAt: ReviewDraft._read_createdAt(json['created_at']),
    expiresAt: ReviewDraft._read_expiresAt(json['expires_at']),
    id: json['id'] as String,
    kind: ReviewDraft._read_kind(json['kind']),
    parentId: json['parent_id'] as String?,
    payload: DraftPayload.fromJson(json['payload'] as Map<String, dynamic>),
    revision: ReviewDraft._read_revision(json['revision']),
    rootId: json['root_id'] as String?,
    school: json['school'] as String,
    targetId: json['target_id'] as String,
    targetKind: ReviewDraft._read_targetKind(json['target_kind']),
    targetName: json['target_name'] as String,
    updatedAt: ReviewDraft._read_updatedAt(json['updated_at']),
    withdrawn: json['withdrawn'] as bool,
  );
}

Map<String, dynamic> _$ReviewDraftToJson(ReviewDraft instance) =>
    <String, dynamic>{
      'created_at': ?ReviewDraft._write_createdAt(instance.createdAt),
      'expires_at': ?ReviewDraft._write_expiresAt(instance.expiresAt),
      'id': instance.id,
      'kind': ?ReviewDraft._write_kind(instance.kind),
      'parent_id': ?instance.parentId,
      'payload': instance.payload.toJson(),
      'revision': ?ReviewDraft._write_revision(instance.revision),
      'root_id': ?instance.rootId,
      'school': instance.school,
      'target_id': instance.targetId,
      'target_kind': ?ReviewDraft._write_targetKind(instance.targetKind),
      'target_name': instance.targetName,
      'updated_at': ?ReviewDraft._write_updatedAt(instance.updatedAt),
      'withdrawn': instance.withdrawn,
    };
