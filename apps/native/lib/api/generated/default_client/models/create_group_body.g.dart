// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_group_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateGroupBody _$CreateGroupBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus_id',
      'description',
      'join_mode',
      'kind',
      'member_limit',
      'name',
      'tags',
      'visibility',
    ],
    requiredKeys: const ['join_mode', 'kind', 'name', 'visibility'],
    disallowNullValues: const [
      'campus_id',
      'description',
      'join_mode',
      'kind',
      'member_limit',
      'name',
      'visibility',
    ],
  );
  return CreateGroupBody(
    campusId: json['campus_id'] as String?,
    description: json['description'] as String?,
    joinMode: CreateGroupBody._read_joinMode(json['join_mode']),
    kind: CreateGroupBody._read_kind(json['kind']),
    memberLimit: CreateGroupBody._read_memberLimit(json['member_limit']),
    name: json['name'] as String,
    tags: (json['tags'] as List<dynamic>?)?.map((e) => e as String).toList(),
    visibility: CreateGroupBody._read_visibility(json['visibility']),
  );
}

Map<String, dynamic> _$CreateGroupBodyToJson(CreateGroupBody instance) =>
    <String, dynamic>{
      'campus_id': ?instance.campusId,
      'description': ?instance.description,
      'join_mode': ?CreateGroupBody._write_joinMode(instance.joinMode),
      'kind': ?CreateGroupBody._write_kind(instance.kind),
      'member_limit': ?CreateGroupBody._write_memberLimit(instance.memberLimit),
      'name': instance.name,
      'tags': ?instance.tags,
      'visibility': ?CreateGroupBody._write_visibility(instance.visibility),
    };
