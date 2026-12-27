// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'revoke_delegation_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RevokeDelegationInputBody _$RevokeDelegationInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['binding_id', 'reason'],
    requiredKeys: const ['binding_id'],
    disallowNullValues: const ['binding_id', 'reason'],
  );
  return RevokeDelegationInputBody(
    bindingId: json['binding_id'] as String,
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$RevokeDelegationInputBodyToJson(
  RevokeDelegationInputBody instance,
) => <String, dynamic>{
  'binding_id': instance.bindingId,
  'reason': ?instance.reason,
};
