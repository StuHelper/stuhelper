// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegationRequest _$WikiDelegationRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['campus', 'section_ids', 'template', 'username'],
    requiredKeys: const ['section_ids', 'template', 'username'],
    disallowNullValues: const ['campus', 'section_ids', 'template', 'username'],
  );
  return WikiDelegationRequest(
    campus: json['campus'] as String?,
    sectionIds: (json['section_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    template: WikiDelegationRequest._read_template(json['template']),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$WikiDelegationRequestToJson(
  WikiDelegationRequest instance,
) => <String, dynamic>{
  'campus': ?instance.campus,
  'section_ids': instance.sectionIds,
  'template': ?WikiDelegationRequest._write_template(instance.template),
  'username': instance.username,
};
