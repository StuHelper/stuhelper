// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegationResult _$WikiDelegationResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['bindings', 'created_bindings'],
    requiredKeys: const ['bindings', 'created_bindings'],
    disallowNullValues: const ['bindings', 'created_bindings'],
  );
  return WikiDelegationResult(
    bindings: (json['bindings'] as List<dynamic>)
        .map((e) => WikiDelegation.fromJson(e as Map<String, dynamic>))
        .toList(),
    createdBindings: (json['created_bindings'] as List<dynamic>)
        .map((e) => WikiDelegation.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiDelegationResultToJson(
  WikiDelegationResult instance,
) => <String, dynamic>{
  'bindings': instance.bindings.map((e) => e.toJson()).toList(),
  'created_bindings': instance.createdBindings.map((e) => e.toJson()).toList(),
};
