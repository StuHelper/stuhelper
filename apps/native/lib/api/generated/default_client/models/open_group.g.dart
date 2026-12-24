// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'open_group.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

OpenGroup _$OpenGroupFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'description',
      'id',
      'join_mode',
      'kind',
      'member_count',
      'member_limit',
      'name',
      'school',
      'short_code',
      'tags',
      'updated_at',
    ],
    requiredKeys: const [
      'campus',
      'description',
      'id',
      'join_mode',
      'kind',
      'member_count',
      'member_limit',
      'name',
      'school',
      'short_code',
      'tags',
      'updated_at',
    ],
    disallowNullValues: const [
      'campus',
      'description',
      'id',
      'join_mode',
      'kind',
      'member_count',
      'member_limit',
      'name',
      'school',
      'short_code',
      'tags',
      'updated_at',
    ],
  );
  return OpenGroup(
    campus: json['campus'] as String,
    description: json['description'] as String,
    id: json['id'] as String,
    joinMode: json['join_mode'] as String,
    kind: json['kind'] as String,
    memberCount: OpenGroup._read_memberCount(json['member_count']),
    memberLimit: OpenGroup._read_memberLimit(json['member_limit']),
    name: json['name'] as String,
    school: json['school'] as String,
    shortCode: json['short_code'] as String,
    tags: (json['tags'] as List<dynamic>).map((e) => e as String).toList(),
    updatedAt: OpenGroup._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$OpenGroupToJson(OpenGroup instance) => <String, dynamic>{
  'campus': instance.campus,
  'description': instance.description,
  'id': instance.id,
  'join_mode': instance.joinMode,
  'kind': instance.kind,
  'member_count': ?OpenGroup._write_memberCount(instance.memberCount),
  'member_limit': ?OpenGroup._write_memberLimit(instance.memberLimit),
  'name': instance.name,
  'school': instance.school,
  'short_code': instance.shortCode,
  'tags': instance.tags,
  'updated_at': ?OpenGroup._write_updatedAt(instance.updatedAt),
};
