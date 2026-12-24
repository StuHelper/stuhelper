// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'expected_revision.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ExpectedRevision _$ExpectedRevisionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision'],
  );
  return ExpectedRevision(
    expectedRevision: ExpectedRevision._read_expectedRevision(
      json['expected_revision'],
    ),
  );
}

Map<String, dynamic> _$ExpectedRevisionToJson(ExpectedRevision instance) =>
    <String, dynamic>{
      'expected_revision': ?ExpectedRevision._write_expectedRevision(
        instance.expectedRevision,
      ),
    };
