// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_admin_legal_draft_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateAdminLegalDraftRequest _$UpdateAdminLegalDraftRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'effective_date',
      'expected_revision',
      'reason',
      'require_reread',
      'translations',
    ],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const [
      'effective_date',
      'expected_revision',
      'reason',
      'require_reread',
      'translations',
    ],
  );
  return UpdateAdminLegalDraftRequest(
    effectiveDate: json['effective_date'] as String?,
    expectedRevision: UpdateAdminLegalDraftRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
    requireReread: json['require_reread'] as bool?,
    translations: (json['translations'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, LocaleContent.fromJson(e as Map<String, dynamic>)),
    ),
  );
}

Map<String, dynamic> _$UpdateAdminLegalDraftRequestToJson(
  UpdateAdminLegalDraftRequest instance,
) => <String, dynamic>{
  'effective_date': ?instance.effectiveDate,
  'expected_revision': ?UpdateAdminLegalDraftRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'reason': ?instance.reason,
  'require_reread': ?instance.requireReread,
  'translations': ?instance.translations?.map(
    (k, e) => MapEntry(k, e.toJson()),
  ),
};
