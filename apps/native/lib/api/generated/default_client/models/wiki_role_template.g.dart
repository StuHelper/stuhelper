// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_role_template.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiRoleTemplate _$WikiRoleTemplateFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['permissions', 'role_code', 'template'],
    requiredKeys: const ['permissions', 'role_code', 'template'],
    disallowNullValues: const ['permissions', 'role_code', 'template'],
  );
  return WikiRoleTemplate(
    permissions: (json['permissions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    roleCode: json['role_code'] as String,
    template: WikiRoleTemplate._read_template(json['template']),
  );
}

Map<String, dynamic> _$WikiRoleTemplateToJson(WikiRoleTemplate instance) =>
    <String, dynamic>{
      'permissions': instance.permissions,
      'role_code': instance.roleCode,
      'template': ?WikiRoleTemplate._write_template(instance.template),
    };
