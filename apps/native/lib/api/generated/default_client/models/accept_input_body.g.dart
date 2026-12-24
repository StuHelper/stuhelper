// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'accept_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AcceptInputBody _$AcceptInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['document_key', 'version'],
    requiredKeys: const ['version'],
    disallowNullValues: const ['document_key', 'version'],
  );
  return AcceptInputBody(
    documentKey: AcceptInputBody._read_documentKey(json['document_key']),
    version: json['version'] as String,
  );
}

Map<String, dynamic> _$AcceptInputBodyToJson(AcceptInputBody instance) =>
    <String, dynamic>{
      'document_key': ?AcceptInputBody._write_documentKey(instance.documentKey),
      'version': instance.version,
    };
