// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'locale_content.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

LocaleContent _$LocaleContentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['html', 'markdown', 'title'],
    requiredKeys: const ['markdown', 'title'],
    disallowNullValues: const ['html', 'markdown', 'title'],
  );
  return LocaleContent(
    html: json['html'] as String?,
    markdown: json['markdown'] as String,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$LocaleContentToJson(LocaleContent instance) =>
    <String, dynamic>{
      'html': ?instance.html,
      'markdown': instance.markdown,
      'title': instance.title,
    };
