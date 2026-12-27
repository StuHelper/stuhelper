// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'visibility_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

VisibilityInputBody _$VisibilityInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'expected_page_revision',
      'reason',
      'revision_id',
    ],
    requiredKeys: const ['action', 'expected_page_revision'],
    disallowNullValues: const [
      'action',
      'expected_page_revision',
      'reason',
      'revision_id',
    ],
  );
  return VisibilityInputBody(
    action: VisibilityInputBody._read_action(json['action']),
    expectedPageRevision: VisibilityInputBody._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    reason: json['reason'] as String?,
    revisionId: json['revision_id'] as String?,
  );
}

Map<String, dynamic> _$VisibilityInputBodyToJson(
  VisibilityInputBody instance,
) => <String, dynamic>{
  'action': ?VisibilityInputBody._write_action(instance.action),
  'expected_page_revision': ?VisibilityInputBody._write_expectedPageRevision(
    instance.expectedPageRevision,
  ),
  'reason': ?instance.reason,
  'revision_id': ?instance.revisionId,
};
