// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_group_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateGroupBody _$UpdateGroupBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'archive',
      'description',
      'expected_revision',
      'join_mode',
      'kind',
      'member_limit',
      'name',
      'tags',
      'visibility',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'archive',
      'description',
      'expected_revision',
      'join_mode',
      'kind',
      'member_limit',
      'name',
      'visibility',
    ],
  );
  return UpdateGroupBody(
    archive: json['archive'] as bool?,
    description: json['description'] as String?,
    expectedRevision: UpdateGroupBody._read_expectedRevision(
      json['expected_revision'],
    ),
    joinMode: UpdateGroupBody._read_joinMode(json['join_mode']),
    kind: UpdateGroupBody._read_kind(json['kind']),
    memberLimit: UpdateGroupBody._read_memberLimit(json['member_limit']),
    name: json['name'] as String?,
    tags: (json['tags'] as List<dynamic>?)?.map((e) => e as String).toList(),
    visibility: UpdateGroupBody._read_visibility(json['visibility']),
  );
}

Map<String, dynamic> _$UpdateGroupBodyToJson(UpdateGroupBody instance) =>
    <String, dynamic>{
      'archive': ?instance.archive,
      'description': ?instance.description,
      'expected_revision': ?UpdateGroupBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'join_mode': ?UpdateGroupBody._write_joinMode(instance.joinMode),
      'kind': ?UpdateGroupBody._write_kind(instance.kind),
      'member_limit': ?UpdateGroupBody._write_memberLimit(instance.memberLimit),
      'name': ?instance.name,
      'tags': ?instance.tags,
      'visibility': ?UpdateGroupBody._write_visibility(instance.visibility),
    };
