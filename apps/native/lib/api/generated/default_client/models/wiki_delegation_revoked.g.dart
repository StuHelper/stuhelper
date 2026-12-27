// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_delegation_revoked.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiDelegationRevoked _$WikiDelegationRevokedFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['remaining_bindings'],
    requiredKeys: const ['remaining_bindings'],
    disallowNullValues: const ['remaining_bindings'],
  );
  return WikiDelegationRevoked(
    remainingBindings: (json['remaining_bindings'] as List<dynamic>)
        .map((e) => WikiDelegation.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiDelegationRevokedToJson(
  WikiDelegationRevoked instance,
) => <String, dynamic>{
  'remaining_bindings': instance.remainingBindings
      .map((e) => e.toJson())
      .toList(),
};
