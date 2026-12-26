// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'protection_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProtectionInputBody _$ProtectionInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_page_revision', 'protection', 'reason'],
    requiredKeys: const ['expected_page_revision', 'protection'],
    disallowNullValues: const [
      'expected_page_revision',
      'protection',
      'reason',
    ],
  );
  return ProtectionInputBody(
    expectedPageRevision: ProtectionInputBody._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    protection: ProtectionInputBody._read_protection(json['protection']),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ProtectionInputBodyToJson(
  ProtectionInputBody instance,
) => <String, dynamic>{
  'expected_page_revision': ?ProtectionInputBody._write_expectedPageRevision(
    instance.expectedPageRevision,
  ),
  'protection': ?ProtectionInputBody._write_protection(instance.protection),
  'reason': ?instance.reason,
};
