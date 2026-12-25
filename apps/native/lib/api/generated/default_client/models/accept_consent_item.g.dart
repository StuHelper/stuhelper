// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'accept_consent_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AcceptConsentItem _$AcceptConsentItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['document_key', 'version'],
    requiredKeys: const ['document_key', 'version'],
    disallowNullValues: const ['document_key', 'version'],
  );
  return AcceptConsentItem(
    documentKey: json['document_key'] as String,
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$AcceptConsentItemToJson(AcceptConsentItem instance) =>
    <String, dynamic>{
      'document_key': instance.documentKey,
      'version': instance.version,
    };
