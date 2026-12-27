// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation_scope.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegationScope _$WikiDelegationScopeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'role_code',
      'section_id',
      'section_names',
      'section_slug',
      'template',
    ],
    requiredKeys: const [
      'campus',
      'role_code',
      'section_id',
      'section_names',
      'section_slug',
      'template',
    ],
    disallowNullValues: const [
      'campus',
      'role_code',
      'section_id',
      'section_names',
      'section_slug',
      'template',
    ],
  );
  return WikiDelegationScope(
    campus: json['campus'] as String,
    roleCode: json['role_code'] as String,
    sectionId: json['section_id'] as String,
    sectionNames: Map<String, String>.from(json['section_names'] as Map),
    sectionSlug: json['section_slug'] as String,
    template: WikiDelegationScope._read_template(json['template']),
  );
}

Map<String, dynamic> _$WikiDelegationScopeToJson(
  WikiDelegationScope instance,
) => <String, dynamic>{
  'campus': instance.campus,
  'role_code': instance.roleCode,
  'section_id': instance.sectionId,
  'section_names': instance.sectionNames,
  'section_slug': instance.sectionSlug,
  'template': ?WikiDelegationScope._write_template(instance.template),
};
