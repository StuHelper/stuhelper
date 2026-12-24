// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'decide_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DecideInputBody _$DecideInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['action', 'category', 'expected_revision', 'reason'],
    requiredKeys: const ['action', 'expected_revision'],
    disallowNullValues: const [
      'action',
      'category',
      'expected_revision',
      'reason',
    ],
  );
  return DecideInputBody(
    action: DecideInputBody._read_action(json['action']),
    category: json['category'] as String?,
    expectedRevision: DecideInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$DecideInputBodyToJson(DecideInputBody instance) =>
    <String, dynamic>{
      'action': ?DecideInputBody._write_action(instance.action),
      'category': ?instance.category,
      'expected_revision': ?DecideInputBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
