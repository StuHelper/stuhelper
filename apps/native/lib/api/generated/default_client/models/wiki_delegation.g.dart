// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegation _$WikiDelegationFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'can_revoke',
      'display_name',
      'id',
      'role_code',
      'section_id',
      'section_names',
      'section_slug',
      'template',
      'user_id',
      'username',
    ],
    requiredKeys: const [
      'campus',
      'can_revoke',
      'display_name',
      'id',
      'role_code',
      'section_id',
      'section_names',
      'section_slug',
      'template',
      'user_id',
      'username',
    ],
    disallowNullValues: const [
      'campus',
      'can_revoke',
      'display_name',
      'id',
      'role_code',
      'section_id',
      'section_names',
      'section_slug',
      'template',
      'user_id',
      'username',
    ],
  );
  return WikiDelegation(
    campus: json['campus'] as String,
    canRevoke: json['can_revoke'] as bool,
    displayName: json['display_name'] as String,
    id: json['id'] as String,
    roleCode: json['role_code'] as String,
    sectionId: json['section_id'] as String,
    sectionNames: Map<String, String>.from(json['section_names'] as Map),
    sectionSlug: json['section_slug'] as String,
    template: WikiDelegation._read_template(json['template']),
    userId: json['user_id'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$WikiDelegationToJson(WikiDelegation instance) =>
    <String, dynamic>{
      'campus': instance.campus,
      'can_revoke': instance.canRevoke,
      'display_name': instance.displayName,
      'id': instance.id,
      'role_code': instance.roleCode,
      'section_id': instance.sectionId,
      'section_names': instance.sectionNames,
      'section_slug': instance.sectionSlug,
      'template': ?WikiDelegation._write_template(instance.template),
      'user_id': instance.userId,
      'username': instance.username,
    };
