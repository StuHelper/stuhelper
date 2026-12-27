// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_delegations_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateDelegationsInputBody _$CreateDelegationsInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus',
      'reason',
      'section_ids',
      'template',
      'username',
    ],
    requiredKeys: const ['section_ids', 'template', 'username'],
    disallowNullValues: const [
      'campus',
      'reason',
      'section_ids',
      'template',
      'username',
    ],
  );
  return CreateDelegationsInputBody(
    campus: json['campus'] as String?,
    reason: json['reason'] as String?,
    sectionIds: (json['section_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    template: CreateDelegationsInputBody._read_template(json['template']),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$CreateDelegationsInputBodyToJson(
  CreateDelegationsInputBody instance,
) => <String, dynamic>{
  'campus': ?instance.campus,
  'reason': ?instance.reason,
  'section_ids': instance.sectionIds,
  'template': ?CreateDelegationsInputBody._write_template(instance.template),
  'username': instance.username,
};
