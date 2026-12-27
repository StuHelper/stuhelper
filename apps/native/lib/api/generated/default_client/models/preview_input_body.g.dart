// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'preview_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PreviewInputBody _$PreviewInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['markdown', 'short_code'],
    requiredKeys: const ['markdown'],
    disallowNullValues: const ['markdown', 'short_code'],
  );
  return PreviewInputBody(
    markdown: json['markdown'] as String,
    shortCode: json['short_code'] as String?,
  );
}

Map<String, dynamic> _$PreviewInputBodyToJson(PreviewInputBody instance) =>
    <String, dynamic>{
      'markdown': instance.markdown,
      'short_code': ?instance.shortCode,
    };
