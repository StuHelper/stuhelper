// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'address_target.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AddressTarget _$AddressTargetFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['short_code'],
    requiredKeys: const ['short_code'],
    disallowNullValues: const ['short_code'],
  );
  return AddressTarget(shortCode: json['short_code'] as String);
}

Map<String, dynamic> _$AddressTargetToJson(AddressTarget instance) =>
    <String, dynamic>{'short_code': instance.shortCode};
