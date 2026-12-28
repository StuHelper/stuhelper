// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'delete_draft_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeleteDraftInputBody _$DeleteDraftInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_draft_revision'],
    requiredKeys: const ['expected_draft_revision'],
    disallowNullValues: const ['expected_draft_revision'],
  );
  return DeleteDraftInputBody(
    expectedDraftRevision: DeleteDraftInputBody._read_expectedDraftRevision(
      json['expected_draft_revision'],
    ),
  );
}

Map<String, dynamic> _$DeleteDraftInputBodyToJson(
  DeleteDraftInputBody instance,
) => <String, dynamic>{
  'expected_draft_revision': ?DeleteDraftInputBody._write_expectedDraftRevision(
    instance.expectedDraftRevision,
  ),
};
