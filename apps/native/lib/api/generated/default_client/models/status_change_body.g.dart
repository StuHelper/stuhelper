// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'status_change_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

StatusChangeBody _$StatusChangeBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'status'],
    requiredKeys: const ['expected_revision', 'status'],
    disallowNullValues: const ['expected_revision', 'status'],
  );
  return StatusChangeBody(
    expectedRevision: StatusChangeBody._read_expectedRevision(
      json['expected_revision'],
    ),
    status: StatusChangeBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$StatusChangeBodyToJson(StatusChangeBody instance) =>
    <String, dynamic>{
      'expected_revision': ?StatusChangeBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'status': ?StatusChangeBody._write_status(instance.status),
    };
