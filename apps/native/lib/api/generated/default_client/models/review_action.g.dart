// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'review_action.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ReviewAction _$ReviewActionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'body',
      'category',
      'expected_revision',
      'reason',
    ],
    requiredKeys: const ['action'],
    disallowNullValues: const [
      'action',
      'body',
      'category',
      'expected_revision',
      'reason',
    ],
  );
  return ReviewAction(
    action: ReviewAction._read_action(json['action']),
    body: json['body'] as String?,
    category: json['category'] as String?,
    expectedRevision: ReviewAction._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$ReviewActionToJson(ReviewAction instance) =>
    <String, dynamic>{
      'action': ?ReviewAction._write_action(instance.action),
      'body': ?instance.body,
      'category': ?instance.category,
      'expected_revision': ?ReviewAction._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
