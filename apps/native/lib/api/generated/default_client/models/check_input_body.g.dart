// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'check_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CheckInputBody _$CheckInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_page_revision', 'reason', 'revision_id'],
    requiredKeys: const ['expected_page_revision', 'revision_id'],
    disallowNullValues: const [
      'expected_page_revision',
      'reason',
      'revision_id',
    ],
  );
  return CheckInputBody(
    expectedPageRevision: CheckInputBody._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    reason: json['reason'] as String?,
    revisionId: json['revision_id'] as String,
  );
}

Map<String, dynamic> _$CheckInputBodyToJson(CheckInputBody instance) =>
    <String, dynamic>{
      'expected_page_revision': ?CheckInputBody._write_expectedPageRevision(
        instance.expectedPageRevision,
      ),
      'reason': ?instance.reason,
      'revision_id': instance.revisionId,
    };
