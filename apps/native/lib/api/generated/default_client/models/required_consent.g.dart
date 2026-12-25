// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'required_consent.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

RequiredConsent _$RequiredConsentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'accepted',
      'digest',
      'document_key',
      'effective_date',
      'title',
      'version',
    ],
    requiredKeys: const [
      'accepted',
      'digest',
      'document_key',
      'effective_date',
      'title',
      'version',
    ],
    disallowNullValues: const [
      'accepted',
      'digest',
      'document_key',
      'effective_date',
      'title',
      'version',
    ],
  );
  return RequiredConsent(
    accepted: json['accepted'] as bool,
    digest: json['digest'] as String,
    documentKey: json['document_key'] as String,
    effectiveDate: json['effective_date'] as String,
    title: json['title'] as String,
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$RequiredConsentToJson(RequiredConsent instance) =>
    <String, dynamic>{
      'accepted': instance.accepted,
      'digest': instance.digest,
      'document_key': instance.documentKey,
      'effective_date': instance.effectiveDate,
      'title': instance.title,
      'version': instance.version,
    };
