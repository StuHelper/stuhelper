// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'delete_moderation_term_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeleteModerationTermRequest _$DeleteModerationTermRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'reason'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'reason'],
  );
  return DeleteModerationTermRequest(
    expectedRevision: DeleteModerationTermRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$DeleteModerationTermRequestToJson(
  DeleteModerationTermRequest instance,
) => <String, dynamic>{
  'expected_revision': ?DeleteModerationTermRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
};
