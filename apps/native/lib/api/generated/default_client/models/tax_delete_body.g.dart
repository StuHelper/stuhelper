// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'tax_delete_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TaxDeleteBody _$TaxDeleteBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'reason'],
  );
  return TaxDeleteBody(
    expectedRevision: TaxDeleteBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$TaxDeleteBodyToJson(TaxDeleteBody instance) =>
    <String, dynamic>{
      'expected_revision': ?TaxDeleteBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
