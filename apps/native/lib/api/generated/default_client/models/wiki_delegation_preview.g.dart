// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation_preview.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegationPreview _$WikiDelegationPreviewFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'already_granted',
      'existing_bindings',
      'target',
      'to_create',
    ],
    requiredKeys: const [
      'already_granted',
      'existing_bindings',
      'target',
      'to_create',
    ],
    disallowNullValues: const [
      'already_granted',
      'existing_bindings',
      'target',
      'to_create',
    ],
  );
  return WikiDelegationPreview(
    alreadyGranted: (json['already_granted'] as List<dynamic>)
        .map((e) => WikiDelegation.fromJson(e as Map<String, dynamic>))
        .toList(),
    existingBindings: (json['existing_bindings'] as List<dynamic>)
        .map((e) => WikiDelegation.fromJson(e as Map<String, dynamic>))
        .toList(),
    target: WikiDelegationUser.fromJson(json['target'] as Map<String, dynamic>),
    toCreate: (json['to_create'] as List<dynamic>)
        .map((e) => WikiDelegationScope.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiDelegationPreviewToJson(
  WikiDelegationPreview instance,
) => <String, dynamic>{
  'already_granted': instance.alreadyGranted.map((e) => e.toJson()).toList(),
  'existing_bindings': instance.existingBindings
      .map((e) => e.toJson())
      .toList(),
  'target': instance.target.toJson(),
  'to_create': instance.toCreate.map((e) => e.toJson()).toList(),
};
