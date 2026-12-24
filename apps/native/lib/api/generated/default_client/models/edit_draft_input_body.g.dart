// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'edit_draft_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EditDraftInputBody _$EditDraftInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'payload', 'withdrawn'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'payload', 'withdrawn'],
  );
  return EditDraftInputBody(
    expectedRevision: EditDraftInputBody._read_expectedRevision(
      json['expected_revision'],
    ),
    payload: json['payload'] == null
        ? null
        : DraftPayload.fromJson(json['payload'] as Map<String, dynamic>),
    withdrawn: json['withdrawn'] as bool?,
  );
}

Map<String, dynamic> _$EditDraftInputBodyToJson(EditDraftInputBody instance) =>
    <String, dynamic>{
      'expected_revision': ?EditDraftInputBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'payload': ?instance.payload?.toJson(),
      'withdrawn': ?instance.withdrawn,
    };
