// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegations.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegations _$WikiDelegationsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['bindings', 'sections', 'templates'],
    requiredKeys: const ['bindings', 'sections', 'templates'],
    disallowNullValues: const ['bindings', 'sections', 'templates'],
  );
  return WikiDelegations(
    bindings: (json['bindings'] as List<dynamic>)
        .map((e) => WikiDelegation.fromJson(e as Map<String, dynamic>))
        .toList(),
    sections: (json['sections'] as List<dynamic>)
        .map((e) => WikiSection.fromJson(e as Map<String, dynamic>))
        .toList(),
    templates: (json['templates'] as List<dynamic>)
        .map((e) => WikiRoleTemplate.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiDelegationsToJson(WikiDelegations instance) =>
    <String, dynamic>{
      'bindings': instance.bindings.map((e) => e.toJson()).toList(),
      'sections': instance.sections.map((e) => e.toJson()).toList(),
      'templates': instance.templates.map((e) => e.toJson()).toList(),
    };
