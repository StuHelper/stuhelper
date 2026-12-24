// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'terms.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Terms _$TermsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['accepted', 'document_key', 'version'],
    requiredKeys: const ['accepted', 'document_key', 'version'],
    disallowNullValues: const ['accepted', 'document_key', 'version'],
  );
  return Terms(
    accepted: json['accepted'] as bool,
    documentKey: json['document_key'] as String,
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$TermsToJson(Terms instance) => <String, dynamic>{
  'accepted': instance.accepted,
  'document_key': instance.documentKey,
  'version': instance.version,
};
