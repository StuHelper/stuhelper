// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_expected.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiExpected _$WikiExpectedFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_page_revision', 'reason'],
    requiredKeys: const ['expected_page_revision'],
    disallowNullValues: const ['expected_page_revision', 'reason'],
  );
  return WikiExpected(
    expectedPageRevision: WikiExpected._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$WikiExpectedToJson(WikiExpected instance) =>
    <String, dynamic>{
      'expected_page_revision': ?WikiExpected._write_expectedPageRevision(
        instance.expectedPageRevision,
      ),
      'reason': ?instance.reason,
    };
