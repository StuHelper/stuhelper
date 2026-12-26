// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'delete_moderation_rule_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeleteModerationRuleRequest _$DeleteModerationRuleRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'reason'],
  );
  return DeleteModerationRuleRequest(
    expectedRevision: DeleteModerationRuleRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$DeleteModerationRuleRequestToJson(
  DeleteModerationRuleRequest instance,
) => <String, dynamic>{
  'expected_revision': ?DeleteModerationRuleRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
};
