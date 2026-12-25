// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_admin_legal_draft_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateAdminLegalDraftRequest _$CreateAdminLegalDraftRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'effective_date',
      'reason',
      'require_reread',
      'translations',
      'version',
    ],
    requiredKeys: const ['version'],
    disallowNullValues: const [
      'effective_date',
      'reason',
      'require_reread',
      'translations',
      'version',
    ],
  );
  return CreateAdminLegalDraftRequest(
    effectiveDate: json['effective_date'] as String?,
    reason: json['reason'] as String?,
    requireReread: json['require_reread'] as bool?,
    translations: (json['translations'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, LocaleContent.fromJson(e as Map<String, dynamic>)),
    ),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$CreateAdminLegalDraftRequestToJson(
  CreateAdminLegalDraftRequest instance,
) => <String, dynamic>{
  'effective_date': ?instance.effectiveDate,
  'reason': ?instance.reason,
  'require_reread': ?instance.requireReread,
  'translations': ?instance.translations?.map(
    (k, e) => MapEntry(k, e.toJson()),
  ),
  'version': instance.version,
};
